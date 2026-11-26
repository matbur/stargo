# Tasks

## 1. Package core

- [x] 1.1 Add `filesystem` package doc plus `ErrOutsideRoot`, `ErrNotFound`, and `ErrNotReadable`; verify `errors.Is` classification with tests for missing, unreadable, and directory paths
- [x] 1.2 Implement root resolution, name cleaning, join, `filepath.Rel` containment, and symlink re-checks; verify nested load, traversal, absolute, empty, and symlink-escape tests
- [x] 1.3 Implement `Path`, `Load`, and `Open` on top of the resolver; verify bytes, streaming reads, and directory rejection tests

## 2. Reloading

- [x] 2.1 Implement the generic `Reloader[T]` and `ReloadOnChange` with mutex, modification-time and size comparison, and stale-on-error behaviour; verify caching, reload-after-rewrite, parse-error retry, and concurrent-call tests

## 3. Variants

- [x] 3.1 Implement `VariantName`, `VariantEncoding`, and `Variants` with br/zstd/gzip preference; verify mapping, unknown encoding, variants present, and unsafe-name tests
- [x] 3.2 Replace the private variant table in `assets` with the shared helpers; verify `go test ./assets` passes unchanged

## 4. Example and documentation

- [x] 4.1 Move the `examples/hello` counter stylesheet into `style.css`, load it with `ReloadOnChange` from the example's source directory, and pass the parsed string through `Page`; verify `go test ./examples/hello/...` and `make test-examples`
- [x] 4.2 Add a README "Filesystem helpers" section covering loading, containment errors, reloading, variants, and the example's source-directory caveat; verify the documented snippet matches the example
- [x] 4.3 Update `ROADMAP.md` 5.6 to mark the filesystem helpers implemented and adjust the status summary; verify no remaining "Remaining" markers for 5.6

## 5. Integration

- [x] 5.1 Run `go test ./...`, `go vet ./...`, and `go test -race ./filesystem ./assets`; verify all pass

## Workflow follow-up

- Archive the change with `openspec archive add-filesystem-helpers`.
- Sync/verify main specs and commit the result.
