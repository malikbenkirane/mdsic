# Deviations from the plan (20261225T0930_issue-39_client-mermaid)

## 02-transformers

- **`mermaidDiv` carries the fence text in a `source` field**: goldmark
  line segments resolve against the render-time buffer, so the plan's
  `Lines().Append([]byte)` sketch does not compile (segments need
  offsets, and render sources differ across calls). Same spirit as
  `codeLiteral`. Golden output `<div class="mermaid">…</div>` is
  unchanged.
- **test helpers follow local style**: no `renderExactly` /
  `ResetClientTestState` in the file; tests use the file's existing
  `chdirTemp` + save/restore-cleanup pattern instead.

## 01-bundle

- **bundle imports instead of `window.__mdsic*` globals**: the plan's
  `entry.js` read `window.__mdsicMermaid`/`__mdsicDomPurify`, so esbuild
  produced a 687-byte bundle containing none of the pinned libraries.
  Replaced with `import mermaid from "mermaid"` /
  `import dompurify from "dompurify"` in `style/bundle/entry.js` so the
  single IIFE actually contains both (the issue's stated intent).
- **dist size 5.4MB, not 1–2MB**: `npm` reality for
  mermaid@12.3.0+dompurify@3.5.0 minified without treeshaking opts.
  Accepted as-is; the issue's "~2 MB embedded per binary" note is
  already conservative ("accepted").
- **`style/bundle/.gitignore` and `style/bundle/package-lock.json`
  committed**: npm ci needs the lockfile; node_modules must be excluded
  from jj snapshots. The repo snapshot cap was raised
  (`snapshot.max-new-file-size 10MiB`) because the dist exceeds jj's
  default 1MiB cap.
- the DOM shim `dshim.js` is written as planned but is not wired into
  the IIFE (the browser entry never calls it); it stays for issue 58's
  headless path.
