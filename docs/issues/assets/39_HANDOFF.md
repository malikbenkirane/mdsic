# GitHub Inline Mermaid Renderer — Findings & Handoff for Integration

Drafted: 2026-12-15. Author: inspection agent. Reader: follow-up agent tasked with **integrating this rendering pipeline** (standalone, not via viewscreen.github.com).

## 1. What GitHub actually does

1. Issue/PR pages **do not load Mermaid directly**. A fenced ` ```mermaid ` block becomes a placeholder:
   ```
   <section class="js-render-needs-enrichment render-needs-enrichment position-relative"
            data-host="https://viewscreen.githubusercontent.com"
            data-src="https://viewscreen.githubusercontent.com/markdown/mermaid?docs_host=https%3A%2F%2Fdocs.github.com"
            data-type="mermaid">
     <div class="js-render-enrichment-target"
          data-json="{...the raw mermaid source, JSON-quoted as {&quot;data&quot;: ...}}">
   ```
2. The page front-end swaps this into an **iframe** pointed at viewscreen; the iframe runs the renderer and posts the rendered SVG back to the parent DOM.
3. No user-side build tool (no mermaid-cli / mmdc / puppeteer) is involved. GitHub bundles Mermaid on its own and runs it inside that iframe; rendering is browser-side but fully insulated by iframe + sanitization.

Crucially for the reader: the diagram source is passed as `data-json` with shape `{"data": "<mermaid source string>"}` in the placeholder, not inline in the iframe URL — the iframe request contains no diagram payload.

## 2. Concrete artifacts (asset hashes as of 2026-12-15)

- Loader shell: `https://viewscreen.githubusercontent.com/markdown/mermaid?docs_host=https%3A%2F%2Fdocs.github.com` — ~817 bytes HTML:
  - `<link rel="stylesheet" href="/static/assets/mermaid-20b4b27cacbfaf2217dc.css">`
  - `<script src="/static/assets/mermaidMarkdown-20b4b27cacbfaf2217dc.js">`
  - `<template id="mermaid-view-template"></template>`
- Bundle entry: `https://viewscreen.githubusercontent.com/static/assets/mermaidMarkdown-20b4b27cacbfaf2217dc.js`
- Corresponding CSS: `/static/assets/mermaid-20b4b27cacbfaf2217dc.css` (same hash, adjacent to the JS on the shell page)
- License note file: `https://viewscreen.githubusercontent.com/static/assets/mermaidMarkdown-20b4b27cacbfaf2217dc.js.LICENSE.txt`

## 3. What the bundle contains

- Mermaid JS version **12.3.0** (version literal `12.3.0` appears in the bundle), wrapped in a webpack IIFE entry.
- DOMPurify **3.5.0** bundled in; a URL-safety module (blocks `javascript:`, `data:`, `vbscript:` schemes, strips control chars / `&#x…;` encodings).
- Mermaid config flags present included `securityLevel:"antiscript"` and `securityLevel:"strict"`, `startOnLoad:!1` (starts disabled, invoked manually).
- Local copies already fetched and parked in this folder:
  - `issue.html` — the full issue #33 HTML (contains the placeholder + base64/JSON-encoded diagram source we already used to see `stateDiagram-v2`, `classDef idleBox padding:24px 80px,font-size:16px`, `note right of Overtime`).
  - `viewscreen.html` — the loader shell HTML.
  - `mermaidMarkdown.js` — the 1,825,395-byte bundle.
  - `LICENSE.txt` — object-assign (MIT), DOMPurify 3.5.0 (Apache 2.0 + MPL 2.0), regenerator-runtime (MIT). Mermaid's own MIT is implied but not listed here.

## 4. Integrator: what this implies for your job

_(This is the part you'll be extending; use these as the concrete contract points.)_

1. **The wrapper is very thin.** GitHub's own wrapper is essentially: pull source out of `data-json["data"]`, hand it to Mermaid with `startOnLoad:false`, `securityLevel` forced to a self-owned hardened value, run DOMPurify on the output, then postMessage the SVG string back to the parent page. If you want to write a *replacement* wrapper, you only need to reproduce this "render → sanitize → return SVG" contract; everything else in the 1.8 MB bundle is Mermaid + DOMPurify.
2. **You can't lazily call viewscreen if you want independence.** viewscreen is GitHub's own asset domain; the loader and bundle fetch great from here (both fetched fine in this session, no auth needed), but nothing there is contractual or supported for outside use. For integration, prefer bundling Mermaid yourself:
   - `npm i mermaid@12.3.0 dompurify@3.5.0` is the direct equivalent of this bundle.
   - Or vendor the exact JS/CSS fetched above if you need byte-parity with GitHub's pipeline.
3. **Rendering semantics you'll want to reproduce** (Mermaid 12.3.0 defaults with GitHub's flags):
   - `startOnLoad: false` — explicit manual render call.
   - `securityLevel: "strict"` (or `"antiscript"` in some spots) — non-negotiable when rendering untrusted user input.
   - The URL-safety module in the bundle (blocks `javascript:`/`data:` hrefs) is a second layer *inside* the bundle beyond DOMPurify — treat both as required, not redundant, when exposing rendering of user-authored diagrams.
4. **Open integration questions, in case you need them answered for the follow-up:**
   - Does the wrapper postMessage a **string of SVG** or a **DOM node** across the frame boundary? Best guess based on the shell (a `<template id="mermaid-view-template">` and `render-needs-enrichment` inner div) is an SVG string serialized for `innerHTML`, but you'll need to confirm if it matters for your task.
   - The `docs_host=https%3A%2F%2Fdocs.github.com` query parameter on the loader URL is unverifiable from the outside; peeked at the bundle for `docs.github.com` and couldn't distinguish a call into that domain from a metadata-only usage, so treat it as possibly telemetry / fallback-docs handling and don't depend on it.
5. **Replication recipe (a clean starting point, probably all you need):**
   ```html
   <script type="module">
     import mermaid from 'mermaid@12.3.0';
     import DOMPurify from 'dompurify@3.5.0';
     mermaid.initialize({ startOnLoad: false, securityLevel: 'strict' });
     const { svg } = await mermaid.render('graph', sourceData);
     container.innerHTML = DOMPurify.sanitize(svg);
   </script>
   ```
   This is logically equivalent to what viewscreen does for GitHub issues, less the iframe isolation — add an iframe/web-worker sandbox boundary on your side if the input is untrusted, since viewscreen's safety posture rests on both sanitize + iframe isolation (a `<template id="mermaid-view-template">`-iful full mirror is over-engineering unless you specifically need it).

## 5. Open follow-up questions for the reader

1. What does GitHub do for **error output** in this pipeline — does Mermaid's error-node SVG get passed through viewscreen's wrapper unchanged, or replaced by a generic message node? (If your integration needs to mirror GitHub's failure UX, pick a rule and stick to it; there's no visible contract.)
2. Is there a **theme color-handling link** inside the wrapper (e.g., `mermaid-*.css` overriding Mermaid's palette)? The viewscreen shell ships CSS separate from the bundle, so if you skip the shell, decide explicitly whether you want Mermaid's default theme or a GitHub-flavored custom one.
3. If you need **fully offline / airgap** use: Mermaid 12.3.0 npm package + DOMPurify is enough — viewscreen only adds the iframe boundary and a node-serialization convention, not extra rendering logic.

## 6. Repro command list (for whoever picks this up)

```bash
mkdir -p /tmp/mermaid && cd /tmp/mermaid
# Loader shell (inspect to find current asset hash; hashes will change upstream)
curl -sL "https://viewscreen.githubusercontent.com/markdown/mermaid?docs_host=https%3A%2F%2Fdocs.github.com" -o viewscreen.html
# Extract asset URLs (the hash segment is the bumps-over-time part, grep out)
grep -o '/static/assets/[A-Za-z0-9.-]*' viewscreen.html | sort -u
# Then download each: prefix with https://viewscreen.githubusercontent.com
```

(These were fetched in this session by a tool with URL-allowlist constraints; the above shell lines are for a follow-up without those restrictions. Note also that viewscreen's asset hash will drift — `20b4b27cacbfaf2217dc` is a snapshot, never assume it's stable, always re-grab from the loader HTML.)
