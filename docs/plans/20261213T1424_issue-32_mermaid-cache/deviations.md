# Deviations

Sub-plan 01 — cache core:

- The plan's `version` field collided with the `version()` method (Go does
  not allow both). Field renamed to `mmdcVersion`.
- `TestKeyDiffersOnSourceAndVersion` asserted `c2.Key("A") != c2.Key("A")`,
  which is impossible; the meaningful assertion (same source under a
  different memoized version differs from the real probe's key) replaced it.
- `Lookup` gained an explicit `tmp-` prefix guard so leftover `tmp-*.svg`
  files from interrupted stores can never be served (the plan's test
  required the behavior; the implementation needed an explicit check).
- `os.Remove` in `TestVersionProbedOnce` is now error-checked (errcheck).

Sub-plan 02 — transformer wiring:

- `-race` showed the version-probe memoization racing between an initial
  render's parallel block goroutines sharing one `*Cache`. `version()` now
  guards the probe with a `sync.Mutex`. This closes a bug the plan did not
  anticipate (empty-block docs were the plan's tests; multi-block docs race).

Sub-plan 03 — CLI flags:

- The transformer's cache resolution originally went straight to
  `mermaid.UserDir`, ignoring the binaries' injected `cacheDirFn` seam, so
  e2e compiles silently used the real user cache. Added an exported
  `transformers.UserCacheDir` hook that `defaultCacheFn` consults; both
  binaries assign their seam into it in `RunE`.
- `cmd/mdsic` reads stdin through a package-level `stdin *os.File` var and
  `stdinIsTerminal` checks that var, so the e2e test can pipe a file.
- The issues-flag wiring test pins flag defaults and the prune early-exit
  outside a repo instead of executing a full render (the package's cwd
  contains a real repo, making a plain run run a real render).
