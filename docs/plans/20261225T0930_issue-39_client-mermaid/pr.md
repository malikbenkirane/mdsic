# Client-side mermaid rendering: embedded bundle, --mermaid flag, GitHub-like shell (issue 39)

## What

Mermaid fences no longer shell out to `mmdc` (headless Chrome) by default.
Both binaries now ship an embedded browser bundle
(mermaid@12.3.0 + dompurify@3.5.0, one classic-script IIFE) and inline
fenced ```` ```mermaid ```` blocks as `<div class="mermaid">…escaped
source…</div>` shells that render at view time — the way GitHub does it.
The pre-39 pipeline is frozen behind `--mermaid=static`, byte-identical
to today. Upgrading pins is a manual rebuild; no CDN, works under
`file://`.

Plan: `docs/plans/20261225T0930_issue-39_client-mermaid/` (five sub-plans,
all executed; deviations in `deviations.md`).

## Pipeline choice

- `--mermaid=client` (default): no `mmdc`, no puppeteer, no SVG sidecars,
  no on-disk cache interaction during render, no mmdc pre-flight.
  Diagrams are theme-aware (light/dark via `data-color-mode` +
  `prefers-color-scheme` Primer tokens) and stay interactive offline.
- `--mermaid=static`: the frozen mmdc + SVG-cache pipeline, reachable for
  byte-identical output. `--ignore-cache` applies only to this mode;
  `--prune-cache` remains a maintenance tool in both.
- Interactive zoom/pan (sandbox) is deferred to issue 44; the headless
  parse pass / `--mermaid-debug` to issue 58.

## Render path (client)

The goldmark transformer gains a `transformers.Client` global (same
spirit as `IgnoreCache`). In client mode every mermaid fence is replaced
after the walk with a `mermaidDiv` node rendered as an escaped div —
mutation still happens post-walk, so the AST stays safe. No goroutines,
cache, or progress bar are touched. `RenderFile` is untouched;
a separate `workspace.RenderFileClient` writes the extended shell
(double `</body></html>` quirk preserved), and both binaries switch
writers on the mode.

## Diagnostics

On in-browser render failure the bundle hides the shell and inserts two
plain `<pre><code>` fail-fences next to it — numbered `N| line` source
plus the mermaid error — matching static mode's established shape.
Numbering is locked by build-time node tests
(`node --test style/bundle/entry.test.mjs`). Per-shell loop continues on
failure so later diagrams still render.

Rendering feedback tracked as issue 40 surfaced and fixed here: with
DOMPurify's default config, flowchart node labels inside
`<foreignObject>` were stripped (empty boxes) because DOMPurify only
allows HTML inside SVG under declared integration points, defaulting to
`annotation-xml`. The bundle's sanitize call now declares
`foreignObject` as an HTML integration point (lowercase key, matching
DOMPurify's parent-tag lookup). A second finding fixed in the same
pass: `mermaid.render` leaves a `#dmermaid-N` staging div in the
document still carrying the raw unsanitized SVG; the bundle removes
those after the render loop. Both facets were verified via
headless-Chrome screenshot before and after.

## Bundle build mechanics

- Source lives in `style/bundle/` (`entry.js`, `entry.mjs`,
  `dshim.js`, `build.mjs`); pins in `package.json`
  (`mermaid@12.3.0`, `dompurify@3.5.0`, esbuild as devDep);
  `npm ci && npm run build` regenerates the committed
  `style/mermaid-bundle-12.3.0.js`. npm/esbuild are build-time only —
  never needed at runtime, `node_modules/` ignored, lockfile committed.
- Dist is ~5.4MB (plan's 1–2MB estimate was low; minified tree, npm
  reality). jj's default 1MiB snapshot cap was raised via repo config
  (`snapshot.max-new-file-size`).
- Deviation recorded: the plan's entry read `window.__mdsicMermaid`
  globals, which produced an empty 687-byte bundle; direct npm imports
  are what actually embed both libraries.
- Workspace byte-parity: `CopyStyle` now copies CSS + bundle; a new
  test asserts copied files byte-match the embeds.

## Breaking change

`--mermaid=client` is the **default**; static rendering now needs an
explicit flag. Anyone scripting around mmdc presence must pass
`--mermaid=static`. README documents the pipeline matrix.

## Test coverage

- `style/`: embed presence and sanity.
- `internal/workspace`: CopyStyle pair copy + byte-match, client shell
  (`data-color-mode="auto"`, bundle script tag, `prefers-color-scheme`),
  existing RenderFile untouched.
- `internal/transformers`: div renderer golden, client mode skips cache
  (cache fn weaponized to `t.Fatal`), client renders with mmdc missing;
  the full pre-existing static suite proves the frozen path.
- `internal/markdown`: client shell surfaces through the public ctors.
- `cmd/mdsic`: flag defaults/validation, mode through `RunE`,
  client-mode skips the mmdc gate; static e2e/mermaid-fail tests now pin
  `--mermaid=static`.
- `cmd/mdsic-issues`: default client, static switch, invalid value
  rejected.
- node tests: `N| line` fence numbering.
- Gate: `go build ./...`, `go test ./...`, `go vet ./...` clean;
  `golangci-lint` shows only the two accepted QF1012 warnings (one per
  shell writer, noted in AGENTS.md).

## Not in this PR

- Manual acceptance checklist (browser, side-by-side vs
  `docs/issues/assets/39_issue.html`, using
  `docs/issues/assets/39_fixtures.md`) — issue 39 stays open until
  signed off; the issue file is NOT moved to `closed/` here.
- Zoom/pan sandbox mode (issue 44), headless parse pass +
  `--mermaid-debug` (issue 58), cache-key versioning work (issue 45).
