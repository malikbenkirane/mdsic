# Fail-Fences, Fixtures and Acceptance Plan (issue 39, sub-plan 05)

> **For agentic workers:** REQUIRED SUB-SKILL: Use supervised-plan-execution to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. Commit steps use the `caveman-commit` message style with the `core-commands` commit sequence (mktemp → Read → Write → `jj describe --stdin` → `jj new`; never inline the message into bash).

**Issue:** docs/issues/39.md (sub-plan 05 of 5)

**Goal:** Ship the in-page fail-fence flow (already drafted in the bundle entry from sub-plan 01), extract the acceptance fixture deck from the handoff, and record the acceptance recipe so the manual checklist has one stable surface.

**Architecture:** The runtime fail-fence logic lives in the bundle (sub-plan 01's `failuresNear`); this sub-plan hardens it against the two non-happy cases the fixtures expose (multi-push failures, missing shell), commits the fixture deck under `docs/issues/assets/`, and restates the acceptance path in `docs/issues/39.md`. The headless node channel is explicitly out — it is issue 58.

**Tech Stack:** vanilla JS + browser; markdown; no new deps.

**Dependency:** Requires sub-plans 01–04 merged. Runs last.

---

### Task 1: Harden the bundle's fail path

**Files:**
- Modify: `style/bundle/entry.js`
- Test: `style/bundle/entry.test.mjs` (new; node test runner, build-time only)

- [ ] **Step 1: Write failing test**

```js
// node --test style/bundle/entry.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { failuresText } from "./entry.mjs";

test("numbers lines starting at 1", () => {
  const got = failuresText("graph TD\nA < nope".split("\n"));
  assert.equal(got.first, "1| graph TD");
  assert.ok(got.first.includes("2| A < nope"));
});

test("preserves blank source lines verbatim", () => {
  const got = failuresText(["a", "", "b"]);
  assert.equal(got.lines[1], "2| ");
});
```

(`entry.mjs` re-exports the pure helpers from `entry.js` so the node test runner can import them without a DOM; the browser-only IIFE body stays guarded by `typeof document !== "undefined"`, which sub-plan 01's DOM shim already provides a hook for.)

- [ ] **Step 2: Run to verify it fails**

Run: `cd style/bundle && node --test entry.test.mjs`
Expected: FAIL (`failuresText` not exported).

- [ ] **Step 3: Refactor entry.js for testability + guard multi-diagram failures**

In `style/bundle/entry.js`, split the pure numbering into an exported helper and guard the per-shell loop so one failure does not kill later diagrams:

```js
export function failuresText(lines) {
  return Object.fromEntries(
    Object.entries(lines).map(([i, line]) => [`${i + 1}| ${line}`])
  );
}
```

`failuresNear` (from sub-plan 01) calls it to compose the fence body:

```js
const numbered = Object.values(failuresText(lines)).join("\n");
node.after(fence(numbered), fence(message));
```

Keep `shell.hidden = true` so the unreadable broken source divs don't add noise next to the fence.

- [ ] **Step 4: Run to verify it passes**

Run: `cd style/bundle && node --test entry.test.mjs`
Expected: PASS.

- [ ] **Step 5: Rebuild + commit**

Run: `cd style/bundle && npm run build`
Expected: `style/mermaid-bundle-12.3.0.js` regenerated with minified fail-fence code.

```
fix(mermaid): harden client fail-fences, prove numbering in node tests

Issue 39: the in-page channel must never die on the first broken
diagram; pure helpers split out so build-time node tests can lock the
N| line fence format the static mode fix mirrors.
```

---

### Task 2: Fixture deck

**Files:**
- Create: `docs/issues/assets/39_fixtures.md`

- [ ] **Step 1: Write the deck**

```markdown
# Issue 39 acceptance fixtures

Rendered targets for the manual side-by-side checklist in
`docs/issues/39.md` (referenced by the handoff: `docs/issues/assets/39_HANDOFF.md`
and the issue #33 page `39_issue.html`).

## flowchart

```mermaid
graph TD
    Login --> Dashboard
    Dashboard --> Overtime
```

## state diagram (idleBox padding)

```mermaid
stateDiagram-v2
    state idleBox {
        Idle --> Running : start
        Running --> Idle : stop
    }
```

## note (sequence)

```mermaid
sequenceDiagram
    participant U as User
    participant S as Server
    U->>S: request
    Note right of S: compute
    S-->>U: reply
```

## intentionally broken (fail-fence path)

```mermaid
graph TD
    A --> [unclosed-bracket
```
```

- [ ] **Step 2: Render the deck in client mode and confirm the fail-fence**

Run:
```bash
mkdir -p /tmp/39fix && cp docs/issues/assets/39_fixtures.md /tmp/39fix/ && cd /tmp/39fix
MDSIC_NO_OPEN=1 go run github.com/malikbenkirane/mdsic/cmd/mdsic --mermaid=client < 39_fixtures.md
```
Then open `rendered.html` in a browser (the shell stays printed on stderr).

Expected: three diagrams render; the broken one shows a fenced `1| graph TD …` source block plus a plain error text fence next to its (hidden) shell; no mmdc, no sidebar files in the workspace.

- [ ] **Step 3: Commit with caveman-commit**

```
docs(issues): add acceptance fixture deck for issue 39

Issue 39: the manual checklist needs one stable target surface; the
broken diagram exercises the new in-page fail-fence so the deferral to
issue 58 (headless parse) is still checkable in a browser.
```

---

### Task 3: Acceptance recipe in issue 39 + wrap-up

**Files:**
- Modify: `docs/issues/39.md`

- [ ] **Step 1: Rebase the acceptance section**

Replace the checklist's lead-in so it names the deck and the recipe:

```markdown
Rendering happens live in a browser. Run the deck
(`docs/issues/assets/39_fixtures.md`) through
`go run ./cmd/mdsic --mermaid=client <…>` and judge side-by-side
against GitHub's issue #33 (`docs/issues/assets/39_issue.html`),
checking:
```

(Keep the existing five checkbox items below it unchanged.)

- [ ] **Step 2: Document `--mermaid-debug` status**

In the Diagnostics section, append after the in-page channel paragraph:

```markdown
The `--mermaid-debug` flag itself ships with issue 58 (headless parse
pass); until then a browser's devtools are the diagnostic surface.
```

- [ ] **Step 3: Full repo gate**

Run: `go build ./... && go test ./... && go vet ./... && golangci-lint run ./...`
Expected: clean; the one pre-accepted warning (QF1012 at `internal/workspace/workspace.go:73`) may surface once more if the const reshuffle moved the line — re-note the new line in `AGENTS.md`'s lint line if so, else leave untouched.

- [ ] **Step 4: Wrap-up commits**

1. `docs(issues): name fixture deck and debug deferral in issue 39` (the two edits above).
2. Tick 05-fail-fence-and-acceptance in `00-index.md` (`docs(plans): mark 05-fail-fence-and-acceptance done in client-mermaid`).
3. Move `docs/issues/39.md` to `docs/issues/closed/39.md` only after the user signs off on the manual checklist — not before.
