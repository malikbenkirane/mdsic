# AGENTS.md

## What this is

`mdsic` is a set of Go CLIs that render/transform Markdown:

- `cmd/mdsic` — main viewer. With piped/redirected stdin it renders the document to `rendered.html`; with a terminal on stdin it batch-renders every `*.md` in the cwd into a fresh temp dir (one `<base>.html` per file plus an `index.html`), leaving the directory untouched.
- `cmd/mdsic-issues` — cobra-based tool that renders `docs/issues/` and `docs/issues/closed/` into flat per-issue pages (`NN.html`) plus a landing page with Open/Closed sections and a warnings table. `--vcs auto|jj|git` picks repo detection (auto: `.jj` wins).
- `cmd/mdsic-reflow` — stdio filter (`cat doc.md | mdsic-reflow`) that unwraps hard-wrapped markdown prose for pasting (impl in `internal/reflow`).

Mermaid code blocks are compiled to SVG via the external `mmdc` CLI and included as images. Renders run through a persistent on-disk cache (`mermaid.Cache`, see-issue-32 semantics below); pre-flight `checkMmdc` gates stdin mode only when the source contains a mermaid fence, and always gates batch mode. Both binaries support `--ignore-cache` (render without the cache) and `--prune-cache` (wipe it, print count and bytes, exit).

## Commands

- Build: `go build ./...` (three binaries: `cmd/mdsic`, `cmd/mdsic-issues`, `cmd/mdsic-reflow`)
- Test all: `go test ./...` — every package has tests except `style/`
- Vet: `go vet ./...` (clean)
- Lint: `golangci-lint run ./...` — no config file, defaults apply. Two known, accepted warnings: QF1012 at `internal/workspace/workspace.go:74` and `:128` (`WriteString(fmt.Sprintf(...))` vs `fmt.Fprintf`, one per shell writer).
- Run main CLI: `go run ./cmd/mdsic < doc.md` (macOS-only in practice — shells out to `open`). With stdin attached to a terminal, batch mode over the cwd.
- Run issues CLI: `go run ./cmd/mdsic-issues` from the repo root (renders `docs/issues/`).
- Run reflow CLI: `cat doc.md | go run ./cmd/mdsic-reflow` — errors to stderr with exit 1; stdout only.

## Repo layout

- `cmd/mdsic/root.go` — cobra-based main CLI orchestration (migrated to cobra for `--ignore-cache`/`--prune-cache`; no subcommands): mode selection via `stdinIsTerminal()`, batch glob + `natural.Compare` sort + per-file render (per-file errors logged and skipped), `writeIndex()` (each entry shows its leading `# Heading 1` when present). Title stays positional via `titleFromArgs` (`strings.Join(args, " ")`); stdin is read through a package-level `stdin *os.File` var (test-swappable). Test seams: `cacheDirFn`/`cacheDir`, `titleFromArgs`; `transformers.IgnoreCache` and `transformers.UserCacheDir` are set in `RunE` before rendering.
- `cmd/mdsic-issues/` — `main.go` (cobra command via `newCmd()` + `--vcs`, `--ignore-cache`, `--prune-cache`; prune exits before repo detection), `index.go` (landing page: Open/Closed sections in reverse natural order), `warnings.go` (folded warnings table; warnings link to the offending issue page). Issue rows are rendered before the index; mutable `Row.Head` values are updated via `setHead` afterward so heads still appear on the index. Owns a `cacheDirFn` seam like `cmd/mdsic`.
- `internal/workspace/` — `TempWorkspace()` (fresh temp dir printed to **stderr**, embedded CSS copied, `os.Chdir` in), `CopyStyle`, `RenderFile`. `PaddingHorizontal` is `"6.47rem"`. Both binaries depend on this global chdir.
- `internal/markdown/` — `New()` (goldmark: toc extender + Linkify + Strikethrough + Table + `parser.WithAutoHeadingID()` + mermaid transformer) and `NewIssues(index, source, &warnings)` (same, plus an issues transformer at priority 100, after Mermaid's 0). `DocTitle(source)` uses a separate plain `goldmark.New()` so the toc-injected `Table of Contents` heading never leaks into titles; resolves numeric refs/entities/escapes; `""` if no leading h1.
- `internal/issues/` — repo detection (`FindRepo`), `List(root)` → open/closed `[]Row` (sorted descending, natural order), ref resolution, warnings (`Warning{Source, Ref}`, collected through a shared slice via `NewTransformer`). Resolves `#NN`, `docs/issues[/closed]/NN.md` paths (incl. inside code spans), bare `NN.md`, and `issue [closed] NN` prose — first matching tier wins per Text node; fenced code blocks are skipped; unresolvable refs produce warnings, not dropped links.
- `internal/transformers/mermaid.go` — goldmark AST transformer for mermaid blocks (concurrency in Gotchas). Renders through `mermaid.Cache.CompileCached`; SVGs are named `<hash>.svg` (64-hex). Package-level `IgnoreCache bool` and `UserCacheDir func() (string, error)` hooks are set by the binaries; tests inject via `defaultCacheFn`. A cache-resolution failure is fatal infra (via `fatal`), not per-block. `codeliteral.go` — custom `codeLiteral` AST node + `CodeLiteralRenderer` producing byte-identical fenced-code HTML (synthesized lines can't ride goldmark source-offset blocks); `Dump` is a no-op, debugger-unfriendly.
- `internal/mermaid/cache.go` — `Cache{Dir}`: key = SHA-256 of source ‖ embedded config ‖ `mmdc --version` (NUL-separated; probe memoized under a mutex once per Cache, lazily). `Lookup` treats empty files and `tmp-`-prefixed names as misses; `Store` writes temp file + `os.Rename` (last-writer-wins is safe: identical key ⇒ identical bytes). `CompileCached(code, ignore)` — hit returns bytes without spawning `mmdc`, miss compiles and stores, `*Failure` is never cached, `ignore` skips lookup and store but keeps the key (workspace names stay hash-named). Package-level `UserDir()` + `Prune(dir)` (wipe all regular files, return count/bytes, missing dir no-op).
- `internal/mermaid/compile.go` + `mmdc-config.json` — `Compile(src, dst)` embeds the config via `go:embed`, writes a fresh temp config per call, and runs `mmdc -c <tempconfig> -b #ffffff -e svg -i - -o -`. Nonzero exit returns `*mermaid.Failure{Err, Output}` (use `errors.As`); stdout+stderr merged into one buffered output. Edit the JSON to change diagram appearance.
- `internal/reflow/` — refill of hard-wrapped prose (serves `mdsic-reflow`). Parse via goldmark, walk the whole AST and record one whole-block replacement `edit` per refillable leaf block (Paragraph, or TextBlock under a ListItem; never a block with a Table ancestor), then apply edits back-to-front. Hand-rolled AST scaffolding lives in `internal/reflow/ast` with its own tests. Parsing never fails; `Reflow(r io.Reader)` is the single error point (reader errors only).
- `internal/natural/` — `Compare(a, b)`: byte-based natural sort; digit runs compare numerically with leading zeros trimmed; ASCII-only (no unicode digits).
- `style/` — `github-markdown.css` embedded as `style.Github`; HTML shells (padding, `<link>`, `body class="markdown-body"`) live in `workspace.RenderFile` and the index writers.
- `toc/` — superseded experiment, **not imported anywhere**. Runtime TOCs and heading IDs come from `go.abhg.dev/goldmark/toc` plus goldmark's auto heading IDs. This dir holds a custom slugger with tests and a fixture (`toc.md`): `(`, `)`, `@` stripped; each space and each `-` becomes one `-`; any other non-alphanumeric silently dropped (the dashes in `#with---more-symbols-there` come from the spaces around `<>`); everything lowercased. Don't wire it back in.
- `docs/issues/NN.md` (open) and `docs/issues/closed/NN.md` (closed) — task specs; first line is `# Title`. Currently open: 6, 7, 11, 13, 14. `docs/plans/YYYYMMDDTHHMM_issue-NN_slug/` holds execution plans: `00-index.md`, numbered phase files, plus `deviations.md` and `pr.md` after execution. Plans are re-planned (new dated dir) rather than edited in place; see the two issue-9 plan dirs. Some loose strays sit directly in `docs/plans/` (dated single files like `20261201T0000_issue-22_mmdc-e-svg.md`, plus `issue-18.md` and `pr_issue-21.md`) — tolerated, don't mass-rename.
- `README.md` — install/usage.

## Mermaid failure semantics and the SVG cache

The formerly documented "failed render deadlocks the process" bug is fixed (closed issue 10) and the mermaid SVG cache shipped (issue 32; see `docs/plans/20261213T1424_issue-32_mermaid-cache/pr.md`). Current behavior:

- Per mermaid block: one goroutine (`wg.Go`), completions sent as events over a buffered channel (cap 1) to a single collector, released by `m.ready` only **after** `ast.Walk` has discovered `count`. AST mutation is deferred: `change` structs are collected and `parent.ReplaceChild` applied after the walk completes — mutating the AST mid-walk is unsafe.
- The collector completes when `done + errCount + infraCount == count`; every outcome increments the progress bar.
- **Diagram failure** (invalid mermaid, `*Failure`): logged and turned into an artifact in place — a log fence plus a numbered fail fence showing the source as `N| line` and the mmdc diagnostic. Rendering continues. Failures are never cached.
- **Infra failure** (e.g. `mmdc` missing on PATH, or cache-dir resolution failing): counted and reported via injectable `fatal(exit)` at the end (`os.Exit` stays out of tests).
- **Cache** (see `internal/mermaid/cache.go` and `cache.go` bullet under Repo layout): lookups and stores are keyed by `<hash>.svg`; concurrent renders racing on the same key duplicate the compile but converge through `os.Rename` (accepted, documented in the pr.md). The version probe's memoization is mutex-guarded.
- SVG images are size-capped via a `style` attribute (`max-height: 500px; width: auto;`) on the image node.

## Gotchas

- The working copy is versioned with **Jujutsu (`jj`)**, not git — there is a `.jj/` dir and no `.git`. Use `jj st`, `jj log`, `jj describe`, `jj commit`. Never run git commands; jj auto-snapshots the working copy into `@` on every invocation.
- Order matters: the temp dir must be created and `os.Chdir` performed **before** parsing, so the transformer's SVG sidecars (named `<64-hex>.svg`) land there as bare filenames that image nodes reference. Anything that globs or reads input sources (batch mode, issues CLI) must capture the original cwd **before** calling `TempWorkspace()` and re-read via that captured path — several call sites carry comments spelling this out.
- The title is positional, not a flag: `titleFromArgs` = `strings.Join(args, " ")` (stdin default `rendered.html`, batch default `Index`, issues title derived from repo meta, overridable positionally). Strings between flags and positionals are handled by cobra; unknown `-x` flags exit 2 via cobra's flag parser. In stdin mode the title is HTML-escaped inside `workspace.RenderFile`.
- Shared mutable hooks (`transformers.IgnoreCache`, `transformers.UserCacheDir`, `defaultCacheFn`, `cacheDirFn` per binary, `stdin`) are process globals — transformer tests must never use `t.Parallel`.
- Cache tests inject `Cache.Dir` via `t.TempDir()`, never the real user cache dir; `os.UserCacheDir()` is not env-redirectable on macOS.
- `workspace.RenderFile` deliberately writes `</body></html>` before the markdown body **and** after it, so every rendered file is technically malformed; browsers recover. Documented in-code — don't clean it up without checking the visual result.
- `hasMermaid` string-sniffs only the exact prefix ` ```mermaid ` — indented or spaced fence variants miss the pre-flight check.
- `mdsic-issues`: `issues.List` **errors on any non-`NN.md` filename** in `docs/issues/` (a stray README breaks the tool) and on duplicate numbers across sides; the prose-tier regex also resolves bare `NN.md` anywhere (open issue 14 tracks prose refs). Legacy format like `NN-side-title.md` or `NN-title.md` will fail.
- The `open` invocation hardcodes macOS (open issue 7); no cross-platform guard. `cmd/mdsic` `main` prints errors with `fmt.Println` (stdout, not stderr) — quirk, not intent.
- Errors from deferred closes are composed with `errors.Join` (e.g. `Compile`, `RenderFile`).
- External deps: goldmark, `go.abhg.dev/goldmark/toc`, `schollz/progressbar/v3`, `spf13/cobra`, `golang.org/x/net` (via Linkify). Go 1.26; module `github.com/malikbenkirane/mdsic` — internal imports must match.
- The shared mermaid cache dir can be emptied manually (or via `--prune-cache`); stale entries can never be served because the key covers source + config + version. Cache writes that die mid-flight leave `tmp-*.svg` files which Lookup ignores.

## Conventions

- Commit messages follow conventional-commit style (`feat:`, `fix(mermaid):`, `docs(issues):`), as seen in `jj log`.
- Tests are table-driven with got/expected pairs (see `toc/toc_test.go` for the style). Newer patterns: `t.Setenv` PATH shims running a fake `mmdc` shell script (transformers tests), `t.Cleanup`-based temp-dir helpers, injectable `fatal`/output hooks keeping `os.Exit` out of tests.
- Skippable errors are logged to stderr with `fmt.Fprintln` and execution continues; per-file/per-issue failures never abort a batch.
