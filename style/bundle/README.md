# mermaid client bundle

Source entry for the embedded client-side renderer (issue 39).

Build (requires node + npm + esbuild; build-time only, never runtime):

    cd style/bundle
    npm ci
    npm run build

Input pins live in `style/bundle/package.json`: `mermaid@12.3.0`,
`dompurify@3.5.0`. Upgrades are manual pin bumps + rebuild; the dist
output is committed at `../mermaid-bundle-<version>.js`.

The bundle runs as a classic script (one fixed IIFE, no ES modules) so
`file://` pages load it without a CORS exception. Entry reads shell
elements of shape `<div class="mermaid">…source as text…</div>`,
renders client-side, sanitizes through DOMPurify, and inserts plain
fail-fence `<pre><code>` blocks next to the shell on failure (no
styled error node).
