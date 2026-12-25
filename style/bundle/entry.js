// mdsic mermaid client bundle entry.
// Pin: mermaid@12.3.0, dompurify@3.5.0 (GitHub parity at issue 39 filing
// time, see docs/issues/assets/39_HANDOFF.md).
//
// The bundle must never be fetched from a CDN and must run as a classic
// script under file://: no bare module imports survive the build.

import mermaid from "mermaid";
import dompurify from "dompurify";
import { failuresText } from "./entry.mjs";

function prefersDark() {
  // data-color-mode=auto must track the system preference the same way
  // the Primer media-query CSS does, or the mermaid theme and the page
  // palette disagree in dark system mode.
  const mode = document.documentElement.getAttribute("data-color-mode");
  if (mode === "light") return false;
  if (mode === "dark" || mode === null) {
    return document.documentElement.matches("[data-color-mode=dark]");
  }
  return window.matchMedia("(prefers-color-scheme: dark)").matches;
}

function mermaidConfig() {
  return {
    startOnLoad: false,
    securityLevel: "strict",
    theme: prefersDark() ? "dark" : "default",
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

// DOMPurify strips HTML content inside <foreignObject> (mermaid node
// labels) unless foreignObject is both an allowed tag and a declared
// HTML integration point. Key is lowercase because DOMPurify matches
// the lowercased parent tag name.
const SANITIZE_CONFIG = {
  ADD_TAGS: ["foreignObject"],
  HTML_INTEGRATION_POINTS: { foreignobject: true },
};

function dropRenderStaging() {
  // mermaid.render leaves its #dmermaid-N staging divs in the document,
  // still carrying the raw, unsanitized SVG. Nothing should read them;
  // remove them once every shell is done.
  document.querySelectorAll("div[id^='dmermaid-']").forEach((n) => n.remove());
}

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
    shell.innerHTML = dompurify.sanitize(svg, SANITIZE_CONFIG);
  }
  dropRenderStaging();
}

mermaid.initialize(mermaidConfig());

renderAll();
