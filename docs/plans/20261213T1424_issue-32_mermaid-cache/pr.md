# PR notes — issue 32 (mermaid cache)

## What

Mermaid diagram renders now run through a persistent on-disk cache
(`os.UserCacheDir()/mdsic/mermaid`). Repeated renders of identical diagram
source skip `mmdc` entirely, workspace SVGs are hash-named (`<key>.svg`
instead of random hex), and both binaries gained `--ignore-cache` and
`--prune-cache`. The dead `svg64` base64 block is deleted (subset of
issue 11). `cmd/mdsic` migrated to cobra; stdin/batch/positional-title
behavior is unchanged without flags.

## Key semantics

- **Key**: SHA-256 of diagram source ‖ embedded `mmdc-config.json` ‖
  `mmdc --version` output (NUL-separated; memoized per process).
- **Atomicity**: stores go through temp file + rename; readers never see
  partial SVGs. Leftover `tmp-*.svg` files and empty entries never served.
- **Failures**: `*Failure` diagrams are never cached; retry after fixing
  source/tooling hits a fresh compile.
- **ignore-cache / prune-cache**: on both binaries; prune wipes and prints
  `removed N cache entries (M bytes)`, exits before any rendering.
- **svg64**: dead since the SVG-filename change; removed here rather than
  tracked further.

## Rationale for accepted duplicate compiles under concurrency

Blocks within one document render on parallel goroutines and separate
`Transform` invocations may run concurrently. Two compiles of identical
source race on the same `<key>.svg` write; since identical source plus
identical config and version yield identical bytes, last-writer-wins via
`os.Rename` is always safe — no reader ever observes a partial or
incoherent file, so we accept the wasted work instead of adding locking
around compiles.

## Test coverage

- Cache unit tests: key determinism/version sensitivity, probe
  memoization, atomic store/lookup round trips, hit/miss/ignore and
  failure-not-cached paths, `UserDir` shape, `Prune` (files, size math,
  missing dir no-op).
- Transformer: hash-named sidecars land in workspace and cache, second
  identical render is a cache hit, ignore-cache recompiles, cache
  resolution failure is fatal infra; concurrent same-key renders converge
  (run with `-race`).
- CLI: positional-title seam, cache-dir seam, e2e piped-stdin runs
  (compile-once → hit → ignore-cache recompile), issues-side flag
  defaults and prune-before-repo-detection exit.
