# Issue 39 acceptance checklist

Walk this sheet after rendering the fixture deck
(`docs/issues/assets/39_fixtures.md`) with

```sh
cd docs/issues/assets/39_fixtures.md-in-temp-dir  # any temp dir works
MDSIC_NO_OPEN=1 go run ./cmd/mdsic < 39_fixtures.md
```

then open `rendered.html` in a browser under `file://` and compare
side-by-side against GitHub's issue-page snapshot
(`docs/issues/assets/39_issue.html`).

For palette work without touching system settings, make pinned
variants of the same page (the bundle picks the mermaid theme from
`data-color-mode`):

```sh
sed 's/data-color-mode="auto"/data-color-mode="light"/' rendered.html > light.html
sed 's/data-color-mode="auto"/data-color-mode="dark"/'  rendered.html > dark.html
```

## Checkbox items

- [ ] **palette (Primer light + dark)**: `light.html` vs `dark.html`,
      node fill, edges, and page harmony readable and coherent in both;
      diagram text visible in both. (Reference: the pre-issue-40-fix
      build had invisible labels.)
- [ ] **layout/spacing**: GitHub sets `diagramPadding:48` and
      `sequence.diagramMarginY:40`; our config does not, so margins
      will differ. Record whether that matters or should become config
      (pending decision, tracked in the issue).
- [ ] **interactive behaviors**: GitHub renders inside viewscreen with
      zoom/pan; the sandbox mode is deferred (issue 44). Accept
      "renders crisp and centered" (`.mermaid { display: flex }`).
- [x] **link styling / focus-visible**: the deck's "links"
      section carries two `click … href` flowchart nodes; anchors
      survive sanitization as `xlink:href` elements and linked-node
      labels render in the accent color (headless-Chrome screenshot,
      2026-12-25, after the `color`/`fill` `!important` fix).
      Focus-visible outline is CSS-driven (`.mermaid :focus-visible`);
      tab into the nodes once to see it.
- [ ] **valid offline under `file://`**: network tab shows only the
      local `github-markdown.css` and `mermaid-bundle-12.3.0.js`; no
      CDN, no server.

## Also check while there

- The intentionally broken fixture hides its shell and shows two plain
  fail-fences (`1| graph TD ...` plus the mermaid error message): the
  in-page diagnostics channel (`--mermaid-debug` itself ships with
  issue 58).
- Dark system preference + `data-color-mode="auto"` must render the
  dark theme (the bundle tracks `prefers-color-scheme`).

## Sign-off

Once all items pass, tick the same boxes in `docs/issues/39.md`, then
move the issue to `docs/issues/closed/39.md`.
