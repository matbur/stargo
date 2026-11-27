# Tasks

## 1. Transport seam

- [x] 1.1 Add `Transport[T]`, `ErrTransportClosed`, `WithOrigin`, `NewWithTransport`, `Origin`, `PublishFrom`, and `Close`; verify local publication forwards, remote events inject with a fresh cursor, and close stops both directions
- [x] 1.2 Add origin stamping and echo suppression; verify an echoed own event is delivered once and a remote event is accepted
- [x] 1.3 Export `ValidSubject` and `ValidPattern` and reuse them in publish, subscribe, and adapters; verify existing invalid-subject and invalid-pattern tests still pass
- [x] 1.4 Add `MemoryTransport` with pattern filtering and bounded per-receiver buffers; verify fan-out, pattern filtering, context cancellation, and a slow receiver

## 2. HTTP transport

- [x] 2.1 Add `relay/httptransport` with `Handler` for `POST /publish` and `GET /events`; verify JSON round trip, origin preservation, invalid publication, and invalid pattern
- [x] 2.2 Add `NewClient` and `Client` implementing `Transport` with reconnect until the context is cancelled or the client is closed; verify two relays exchange events over `httptest` and a publisher does not receive its own event twice
- [x] 2.3 Add package documentation for the hub and node deployment shape and the at-most-once, live-only limits

## 3. Chat-room example

- [x] 3.1 Add `CHAT_ADDR`, `CHAT_HUB`, and `CHAT_HUB_URL` to `app/config`; reject setting hub and hub URL together in `main`
- [x] 3.2 Build the relay with the HTTP client transport in node mode and mount the hub handler at `/relay/` in hub mode; verify the single-process default is unchanged
- [x] 3.3 Add a two-instance test over one file-backed SQLite database that posts a message through the hub and reads the resulting patch from the node's live stream
- [x] 3.4 Update `examples/chat-room/README.md` with cluster mode, `CHAT_ADDR`, and the shared-database requirement

## 4. Documentation and roadmap

- [x] 4.1 Update `relay/doc.go` and `README.md` with the transport contract, origin rules, cursor scope, HTTP hub, and at-most-once semantics
- [x] 4.2 Update `ROADMAP.md` 5.5 and the status summary to mark cross-process transports done and name the remaining optional adapters
- [x] 4.3 Update the README examples table and `Makefile` if the chat-room run instructions change

## 5. Verification

- [x] 5.1 Run `gofmt -l .`, `go vet ./...`, `go test ./...`, and `go test -race ./relay/...`
- [x] 5.2 Run `make test-examples` and confirm the chat-room module passes under `-race`
- [x] 5.3 Run `openspec validate add-relay-transports --strict`

## Workflow follow-up

- Archive the change with `openspec archive add-relay-transports`.
- Sync the delta into the main `relay` spec and verify the result.
- Commit the implementation, example, specs, and roadmap updates.
