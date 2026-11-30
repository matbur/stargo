# Proposal

## Why

Handlers that are not reading HTML forms have no shared way to read a request
body, and the server has no application-wide cap or timeout for bodies that a
handler reads directly. Every deployment must therefore repeat its own limit
and status mapping, and an oversized or stalled upload can reach handler code
unbounded. This is roadmap item 6.3 and the next P0 gap after response
compression.

## What Changes

- Add `stargo.RequestPolicy` with maximum body bytes, maximum header bytes,
  read-header timeout, body timeout, idle timeout, and shutdown drain, applied
  with `stargo.WithRequestPolicy`.
- Apply the policy in `Serve`: set `MaxHeaderBytes`, header and idle timeouts,
  and shutdown drain on the underlying server; wrap every request body with the
  global body limit and body timeout before the handler runs.
- Add `Ctx.Body(limit)` and `Ctx.BodyJSON(target, limit)` with a single-read
  contract, an explicit per-call maximum, and typed errors for too large,
  timeout, malformed JSON, unsupported media type, and a repeated read.
- Map those errors to `413`, `408`, `415`, and `400` when returned from a
  handler, keeping the underlying cause in the request span.
- Make `forms.Read` and `signals.Read` honor the effective policy body cap
  unless the caller asks for a smaller limit, so one policy governs form,
  signal, and generic body reads.
- Use the policy and the new helpers in `examples/hello`, and cover the limit,
  timeout, media-type, and repeated-read behavior with tests.
- Update the README and roadmap.

## Capabilities

### New Capabilities

- `request-policy`: application-wide request body, header, and timeout policy,
  generic body helpers on `Ctx`, and their error-to-status mapping.

### Modified Capabilities

- `form-parsing`: the form reader takes its body cap from the request policy
  unless a smaller explicit limit is given.
- `request-signals`: the signals reader takes its payload cap from the request
  policy unless a smaller explicit limit is given.

## Impact

- New `policy.go`, `body.go`, and tests in the root package; new internal
  `internal/request` package for the body wrapper and context cap shared with
  `forms` and `signals`.
- `app.go` and `server.go` apply the policy; `ctx.go` and `errors.go` gain the
  body helpers and status mapping.
- `forms/forms.go` and `signals/signals.go` adopt the effective body cap.
- `examples/hello` configures a policy and maps a too-large signals payload;
  `examples/hello/app/app_test.go` covers it.
- `README.md` and `ROADMAP.md` 6.3 and its order list.
