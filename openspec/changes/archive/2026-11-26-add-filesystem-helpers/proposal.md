# Proposal

## Why

Applications that load templates or assets from disk have no shared helper for
safe path resolution, reload-on-change, or precompressed sibling lookup. The
`assets` package already encodes those rules for its fixed index, but nothing
reuses them for files read at runtime, so every application would repeat the
containment checks and the `.br`/`.zst`/`.gz` mapping. Roadmap item 5.6 covers
that remaining gap.

## What Changes

- Add a `filesystem` package with `Load`, `Open`, and `Path` helpers that join a
  name under a root, reject absolute paths and traversal, resolve symlinks, and
  refuse results outside the root.
- Return sentinel errors that distinguish a path outside the root, a missing
  file, and a file that exists but cannot be read.
- Add `ReloadOnChange`, a generic, concurrency-safe loader that caches a parsed
  value and reparses it when the file's modification time or size changes.
- Add shared precompressed variant helpers (`VariantName`, `VariantEncoding`,
  `Variants`) in server preference order: brotli, zstd, gzip.
- Refactor `assets` to use the shared variant naming instead of its private
  suffix table.
- Update the `examples/hello` counter to load its stylesheet from disk with
  `ReloadOnChange`, so editing the CSS takes effect without a rebuild.
- Update `README.md` and `ROADMAP.md`.

## Capabilities

### New Capabilities

- `filesystem-helpers`: confined file loading, change-aware reloading, and
  precompressed variant lookup for files read from a directory.

### Modified Capabilities

None. `assets` keeps its observable behavior; it only reuses the shared variant
naming internally.

## Impact

- New package `filesystem` with tests.
- `assets` imports `filesystem` for variant naming; no behavior change.
- `examples/hello` gains a stylesheet file on disk and a reloading loader.
- `README.md` gains a filesystem section; `ROADMAP.md` marks 5.6 complete.
- No new module dependencies.
