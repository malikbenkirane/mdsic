// mdsic mermaid client bundle entry.
// Pin: mermaid@12.3.0, dompurify@3.5.0 (GitHub parity at issue 39 filing
// time, see docs/issues/assets/39_HANDOFF.md).
//
// The bundle must never be fetched from a CDN and must run as a classic
// script under file://: no bare module imports survive the build.

import mermaid from "mermaid";
import dompurify from "dompurify";
// eslint-disable-next-line no-unused-vars -- bundled here so the helpers ship with the IIFE.
import { failuresText } from "./entry.mjs";

function mermaidConfig() {
  const dark = document.documentElement
    .matches("[data-color-mode=dark]");
  return {
    startOnLoad: false,
    securityLevel: "strict",
    theme: dark ? "dark" : "default",
  };
}

function failuresNear(node, lines, message) {
  // Two plain <pre><code> blocks, the same shape as static mode's
  // fail-fences (see docs/issues/39.md, Diagnostics): numbered source,
  // then the error as plain text. textContent only — no sanitizer
  // surface of its own.
  const fence = (text) => {
    const pre = document.createElement("pre");
    const code = document.createElement("code");
    code.textContent = text;
    pre.appendChild(code);
    return pre;
  };
  const numbered = failuresText(lines).text;
  node.after(fence(numbered), fence(message));
}

mermaid.initialize(mermaidConfig());

async function renderAll() {
  const shells = document.querySelectorAll("div.mermaid");
  for (const [index, shell] of shells.entries()) {
    const source = shell.textContent;
    let svg;
    try {
      const { svg: rendered } = await mermaid.render(
        "mermaid-" + index, // anchor id, unique per diagram
        source,
      );
      svg = rendered;
    } catch (err) {
      shell.hidden = true;
      failuresNear(
        shell,
        source.replace(/\n$/, "").split("\n"),
        String(err && err.message ? err.message : err),
      );
      continue;
    }
    shell.innerHTML = dompurify.sanitize(svg);
  }
}

renderAll();
