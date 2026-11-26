# Tasks

## 1. Negotiation and compressor

- [x] 1.1 Add `zstd` to the supported encodings with preference `br`, `zstd`, `gzip`, and test explicit, refused, quality-ordered, tied, and wildcard negotiation.
- [x] 1.2 Add the zstd compressor with bounded concurrency and window, propagate constructor errors, and test body decoding, headers, per-event flush, and close.

## 2. Example

- [x] 2.1 Update the chat-room module dependencies and add a live-stream test that asserts `Content-Encoding: zstd` for a client that accepts zstd.
- [x] 2.2 Update `examples/chat-room/README.md` for the third framework dependency.

## 3. Documentation

- [x] 3.1 Update `README.md`, `sse/doc.go`, and `sse/stream.go` for zstd and the preference order.
- [x] 3.2 Update `ROADMAP.md` 5.2 and the status summary to mark zstd done.

## 4. Verification

- [x] 4.1 Run `gofmt -l .`, `go vet ./...`, `go test ./...`, and `go test -race ./sse`; confirm all are clean.
- [x] 4.2 Run `make test-examples`; confirm the example modules still pass.
- [x] 4.3 Run `openspec validate add-zstd-compression --strict`; confirm the change passes.

## Workflow follow-up

- Archive the change with `openspec archive add-zstd-compression`.
- Sync the delta into the main `sse-streams` spec and verify the result.
- Commit the implementation, example, specs, and roadmap updates.
