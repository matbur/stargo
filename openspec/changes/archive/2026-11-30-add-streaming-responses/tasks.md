# Tasks

## 1. Writer core

- [x] 1.1 Export `ErrResponseStarted` and add `ErrResponseComplete` and
      `ErrResponseAborted`, keeping the existing message strings, and verify
      `go test ./...` still passes.
- [x] 1.2 Add `ResponseState`, `StreamWriter`, and `Ctx.StreamWriter` with
      header access, status validation, implicit `200`, started and completion
      checks, `Close`, and `State`; verify with a table test that covers each
      state and the second-response and write-after-close errors.
- [x] 1.3 Record the final status in the request span and verify with a test
      that reads a finished span.
- [x] 1.4 Add client-gone tracking on write and flush errors, set
      `request.client_left`, and verify with a failing writer test.

## 2. Flush, abort, and compression

- [x] 2.1 Flush through `http.NewResponseController` and verify a chunked
      response arrives before the handler returns, using a test server and a
      reader that consumes the first chunk while the handler is blocked.
- [x] 2.2 Implement `Abort` for idle and started responses, make `Ctx.finish`
      abort a started response whose abort was ignored, and verify an aborted
      partial body is not seen as a complete response.
- [x] 2.3 Add tests for `HEAD`, a known `Content-Length`, unknown-length
      chunked framing, and concurrent writes that do not interleave bytes.
- [x] 2.4 Verify a streamed response through `stargo.Compress` reaches a
      brotli client progressively and decodes to the written bytes, and that an
      early flush below the minimum size stays identity.

## 3. Documentation

- [x] 3.1 Document the streaming writer in `README.md` next to the response
      helpers and compression sections, and verify the example compiles as
      written.
- [x] 3.2 Update `ROADMAP.md` 6.2 and the backlog order to mark streaming
      responses done.

## 4. Example and verification

- [x] 4.1 Add a progressive route to `examples/hello` that streams status
      chunks and a test that observes the first chunk before completion; verify
      with `make test-examples`.
- [x] 4.2 Run `gofmt -l .`, `go vet ./...`, `go test ./...`, and
      `openspec validate add-streaming-responses --strict`.

## Workflow follow-up

- Sync the delta specs into the main `streaming-responses` and `http-app`
  specs.
- Archive the change.
- Commit the implementation, example, specs, and roadmap updates.
