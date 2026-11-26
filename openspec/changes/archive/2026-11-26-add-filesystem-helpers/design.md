# Design

## Context

See `proposal.md` - Why. `assets` already resolves names safely and indexes
`.br`, `.zst`, and `.gz` siblings, but only for a fixed startup index. The new
package serves runtime reads: templates, partials, and development stylesheets.
It must not depend on `assets`, because `assets` is the higher-level handler.

## Goals / Non-Goals

**Goals:**

- One place for root confinement, error classification, reload-on-change, and
  precompressed sibling naming.
- A small API that reads naturally in a handler: `filesystem.Load(root, name)`.
- No new module dependency and no background goroutines or file watchers.
- Reuse the variant naming from `assets` so the two cannot drift.

**Non-Goals:**

- Serving HTTP responses; that stays in `assets`.
- Watching files with `fsnotify`; reload happens on the next call.
- A virtual filesystem abstraction; `assets.FS` already covers `fs.FS`.
- Hot reload of Go code or templates compiled into the binary.

## Decisions

### Package-level functions with an explicit root

The public surface is `Path`, `Load`, `Open`, and `Variants`, each taking
`root, name`, plus `ReloadOnChange` returning a `*Reloader[T]`. A `Root` value
that resolves once and caches the root path was rejected: the helpers are used
from handlers and reload loaders, the root is a constant in application code,
and re-resolving it keeps the API flat and avoids a second way to spell the same
operation.

### Confinement by cleaning, joining, and resolving symlinks

Resolution rejects empty, absolute, and NUL-containing names, cleans the name,
and rejects a result equal to `..` or prefixed by `../`. It then joins the name
to the symlink-resolved root and calls `filepath.EvalSymlinks` on the result,
checking containment again. The second check is what catches a symlink inside
the root that points outside it. `filepath.Rel` is the containment test, so a
sibling directory whose name starts with the root's name is not mistaken for a
child.

Names are rejected before any disk access when they are syntactically outside
the root. This keeps traversal attempts from leaking whether a file exists.

### Three sentinel errors

`ErrOutsideRoot`, `ErrNotFound`, and `ErrNotReadable` are wrapped with `%w`, so
callers use `errors.Is` and still get the offending name in the message. A
directory passed to `Load` or `Open` is not readable as a file, so it maps to
`ErrNotReadable`; permission and other I/O failures map there too. A missing
root is `ErrNotFound`, and a root that is not a directory is `ErrNotReadable`.

### Generic reloader with stat-based invalidation

`ReloadOnChange(root, name, parse)` returns a `*Reloader[T]` whose `Load` method
stats the file, compares modification time and size with the cached version, and
only then reads and parses. A mutex serializes calls, which also protects the
cached value. Parsing under the lock is acceptable: reloads are rare and the
parse callback is user code that is not expected to re-enter the loader.

An alternative was an `fsnotify` watcher with a background goroutine. It costs a
dependency, needs lifecycle management, and still cannot reload a file that
changed while the process was not watching. Stat on demand is simpler and fits
the development use case.

On a read or parse error the cache is marked stale, so the next call retries
instead of serving the previous value. Serving stale content after a broken edit
is worse than returning the error to the developer.

### Shared variant naming

`VariantName`, `VariantEncoding`, and `Variants` live in `filesystem`. The first
two are pure naming helpers, and `assets` replaces its private suffix table with
them. `Variants` stats the three siblings under a resolved root and returns the
readable encodings in `br`, `zstd`, `gzip` order. It skips unreadable siblings
but surfaces errors from the identity name, so a traversal attempt is not
silently reported as "no variants".

### Example loads its stylesheet from source

`examples/hello` locates its own package directory with `runtime.Caller` and
loads `style.css` through `ReloadOnChange`, passing the parsed string to the
page. A real application takes the root from configuration or a flag; the
example uses the source directory so `make run` and `go test` agree no matter
which working directory they start from. The README notes the distinction.

## Risks / Trade-offs

- [Modification times have coarse granularity on some filesystems] → The cache
  also compares size, and editors normally change one or both.
- [A file can change between stat and read] → Accepted; reloading is a
  development aid and the next call corrects it.
- [Symlink checks are subject to a time-of-check/time-of-use race] → The window
  is small and the process already trusts its own root; the check blocks
  accidental escapes, not a hostile local writer.
- [Parsing under the reloader lock can stall concurrent readers] → Reloads only
  happen after a change; a slow parse blocks readers briefly rather than
  returning a torn value.
- [Moving variant naming into `filesystem` changes an import in `assets`] →
  Existing asset tests cover every variant path and stay unchanged.

## Migration Plan

None. This is a new package plus an internal refactor with no data or API
migration.

## Open Questions

None.
