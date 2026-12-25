// Minimal DOM shim for the headless parse path (issue 58 executes this
// bundle under node). In a browser it is a no-op.
export default function shimGlobals(target) {
  if (typeof document === "undefined") {
    // node only: fall back to the smallest global surface the parse
    // path touches; issue 58 owns deepening it.
    return { document: { createElement: () => ({}), forms: {} } };
  }
  return target;
}
