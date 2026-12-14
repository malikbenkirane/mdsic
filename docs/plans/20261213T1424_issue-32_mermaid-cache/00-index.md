# Mermaid cache (issue 32) — Index

**Issue:** docs/issues/32.md

Sub-plans (execution order):

- [x] `01-cache-core` — `mermaid.Cache{Dir}`: version probe, hash key, lookup, atomic store, `CompileCached`, `UserDir`, `Prune`
- [x] `02-transformers-caching` — wire `Cache` into the mermaid transformer, `<hash>.svg` naming, delete the dead `svg64` block
- [x] `03-cli-flags-cobra` — cobra migration of `cmd/mdsic`, `--ignore-cache` and `--prune-cache` on both binaries

Concurrent-eligible batches: `[01-cache-core]`, `[02-transformers-caching, 03-cli-flags-cobra]`

Why this order and split: `01` is the pure library layer with the heaviest test
surface (fake `mmdc` shims) and everything else depends on its API. `02`
(`internal/transformers`) and `03` (`cmd/`) touch disjoint files and both depend
only on `01`, so each batch is the safe unit for one concurrent session; same-file
edits stay within a batch.

Legend decisions carried across all sub-plans (from the grill-me session):

- [**location**] one shared user cache dir from `os.UserCacheDir()`
- [**key contents**] SHA-256 over mermaid source + embedded `mmdc-config.json` + `mmdc --version`
- [**modes**] stdin, batch, and issues CLI all hit the same cache
- [**hits**] hits are copied into the workspace as bare `<hash>.svg` filenames
- [**failures**] `*Failure` diagrams are never cached
- [**atomicity**] cache writes go through temp file + `os.Rename`
- [**probe**] `mmdc --version` runs once per process, lazily
- [**svg64**] the dead base64 block goes out in this work
- [**api**] `mermaid.Compile` stays pure; `mermaid.Cache` owns lookup/write/prune
- [**races**] duplicate compiles accepted, rename keeps them safe; rationale goes in the PR doc
- [**prune**] `--prune-cache` wipes the cache dir, prints count and bytes, exits
- [**ignore-cache**] `--ignore-cache` on both binaries, bypassing lookup and store
- [**tests**] injected `Cache.Dir`, fake `mmdc` shim counting invocations
