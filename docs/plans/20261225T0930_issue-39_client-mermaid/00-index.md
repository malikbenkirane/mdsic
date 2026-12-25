# Client-Side Mermaid Rendering — Index

**Issue:** docs/issues/39.md

Sub-plans (execution order):

- [x] 01-bundle — esbuild IIFE build recipe, embed under `style/`, workspace copy
- [x] 02-transformers — client-mode mermaid transformer; static path frozen behind mode
- [x] 03-binaries — `--mermaid=client|static` flag in `mdsic` and `mdsic-issues`; pre-flight and bar behavior
- [x] 04-shell-theme — `data-color-mode="auto"` shell markup + hand-minimalized Primer light/dark variables
- [ ] 05-fail-fence-and-acceptance — in-page fail-fence render flow, fixture deck, acceptance recipe

Concurrent-eligible batches: `[01-bundle, 04-shell-theme], [02-transformers, 03-binaries], [05-fail-fence-and-acceptance]`
(01 and 04 are disjoint file scopes and can run in concurrent sessions; 02 depends on 01's embedded asset name, 03 depends on 02's mode plumbing; 05 depends on all of them.)

Why this order and split: asset first (everything names it), binary surface after the mode plumbing exists, theme independent of logic, diagnostics/acceptance last against the assembled pipeline. Each batch is the safe unit for one concurrent session; same-file edits stay within a batch.
