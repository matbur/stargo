# Tasks

## 1. Shared encoder seam

- [x] 1.1 Add `internal/compress` with the writer interface, encoder factory,
      level validation, `Vary` helper, and directive check.
- [x] 1.2 Move `sse` encoder construction and `Vary` handling onto the shared
      package without changing SSE behavior or headers.
- [x] 1.3 Keep the existing SSE compression tests green.

## 2. Middleware

- [x] 2.1 Add `stargo.Compress` with negotiation, eligibility, buffered
      decision, progressive flush, and header handling.
- [x] 2.2 Add options for enablement, minimum size, allowlist, gzip level,
      brotli quality, zstd level, and zstd window.
- [x] 2.3 Map `STARGO_COMPRESSION` and `STARGO_COMPRESSION_MIN_SIZE` with
      explicit options taking precedence.
- [x] 2.4 Add tests for negotiation, refusal, min size, `HEAD`, `206`, already
      encoded, `no-transform`, disallowed types, header preservation, early
      flush, flush after compression, event-stream pass-through, configuration,
      and environment precedence.
- [x] 2.5 Run `gofmt -l .`, `go vet ./...`, and `go test ./...`.

## 3. Example

- [x] 3.1 Register the middleware in `examples/hello` before the debug
      inspector.
- [x] 3.2 Add a test that a brotli-accepting client receives a decodable
      compressed page and that the default request stays readable.
- [x] 3.3 Run `make test-examples`.

## 4. Documentation

- [x] 4.1 Document compression in `README.md` and update the dependency and
      not-included wording.
- [x] 4.2 Update `ROADMAP.md` 6.1 and the order list to mark response
      compression done.
- [x] 4.3 Run `openspec validate add-response-compression --strict`.

## Workflow follow-up

- Sync the delta into the main `response-compression` spec.
- Archive the change.
- Commit the implementation, example, specs, and roadmap updates.
