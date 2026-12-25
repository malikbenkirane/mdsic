// Pure helpers split out of entry.js so the build-time node test
// runner can import them without a DOM. The browser-only IIFE body
// stays in entry.js.
export function failuresText(lines) {
  const numbered = lines.map((line, i) => `${i + 1}| ${line}`);
  return { first: numbered[0], lines: numbered, text: numbered.join("\n") };
}
