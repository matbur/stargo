# response-compression Specification

## Purpose

Defines opt-in whole-response compression: encoding negotiation, eligibility,
response headers, progressive writes, and configuration for ordinary and
streamed responses.

## Requirements

### Requirement: Opt-in middleware
Whole-response compression SHALL be opt-in through a middleware that an
application registers before serving requests. A response SHALL stay identity
when the middleware is not registered.

#### Scenario: Middleware registered
- **WHEN** an application registers the compression middleware and a handler
  sends a compressible response to a client that accepts an encoding
- **THEN** the body is compressed and the response carries `Content-Encoding`

#### Scenario: Middleware absent
- **WHEN** an application does not register the compression middleware
- **THEN** every response body is written as identity bytes

### Requirement: Encoding negotiation
The middleware SHALL negotiate brotli, zstd, or gzip from `Accept-Encoding`,
honoring q-values, excluding an encoding explicitly refused with `q=0`, and
preferring brotli, then zstd, then gzip when qualities tie. An explicit
`q=0` refusal SHALL win over a wildcard.

#### Scenario: Brotli accepted
- **WHEN** the request advertises `br`
- **THEN** a compressible response uses brotli and sets `Content-Encoding: br`

#### Scenario: Zstd preferred over gzip
- **WHEN** the request advertises `zstd` and `gzip` with equal quality and no
  brotli
- **THEN** the response uses zstd

#### Scenario: Quality wins
- **WHEN** the request advertises `br;q=0.2, zstd;q=0.5, gzip;q=0.9`
- **THEN** the response uses gzip

#### Scenario: Gzip refused
- **WHEN** the request contains `gzip;q=0`
- **THEN** the response stays identity and sets no `Content-Encoding`

#### Scenario: Explicit refusal beats wildcard
- **WHEN** the request contains `gzip;q=0, *;q=1`
- **THEN** the response does not use gzip

#### Scenario: No acceptable encoding
- **WHEN** the request has no `Accept-Encoding` header or accepts only identity
- **THEN** the response stays identity and sets no `Content-Encoding`

### Requirement: Eligibility
The middleware SHALL compress only whole responses whose status, method,
content type, and existing headers allow it. It SHALL skip `HEAD` requests,
`1xx`, `204`, `206`, and `304` responses, responses that already carry
`Content-Encoding`, responses with `Cache-Control: no-transform`, content types
outside the allowlist, event streams, and bodies smaller than the minimum size.

#### Scenario: HEAD request
- **WHEN** a handler answers a `HEAD` request with a compressible content type
- **THEN** the response has no body and no `Content-Encoding`

#### Scenario: Small body
- **WHEN** a compressible response body is smaller than the configured minimum
- **THEN** the body is written as identity bytes

#### Scenario: Event stream
- **WHEN** a handler starts a `text/event-stream` response
- **THEN** the middleware passes the stream through and does not add a second
  `Content-Encoding`

#### Scenario: Already encoded
- **WHEN** a handler sets `Content-Encoding` before writing the body
- **THEN** the middleware does not re-encode the body

#### Scenario: No transform
- **WHEN** a handler sets `Cache-Control: no-transform`
- **THEN** the body is written as identity bytes

#### Scenario: Partial content
- **WHEN** a handler writes a `206` response
- **THEN** the body is written as identity bytes

#### Scenario: Disallowed content type
- **WHEN** a handler sends a content type outside the allowlist
- **THEN** the body is written as identity bytes

### Requirement: Response headers
A compressed response SHALL carry the selected `Content-Encoding` and
`Vary: Accept-Encoding`, SHALL omit `Content-Length`, and SHALL keep the
handler's `Content-Type` and cache headers. An identity response SHALL keep the
headers the handler set.

#### Scenario: Compressed headers
- **WHEN** an HTML response is compressed
- **THEN** it carries `Content-Encoding`, `Vary: Accept-Encoding`, and the
  original `Content-Type`, and carries no `Content-Length`

#### Scenario: Vary not duplicated
- **WHEN** a handler already set `Vary: Accept-Encoding`
- **THEN** the response contains one `Accept-Encoding` entry

#### Scenario: Identity headers preserved
- **WHEN** a response is not compressed
- **THEN** `Content-Type`, cache headers, and any `Content-Length` the handler
  set are preserved

### Requirement: Progressive writes
A handler that flushes before the body reaches the minimum size SHALL commit an
identity response. A response that started identity SHALL NOT switch to a
compressed body mid-response. A handler that flushes after compression started
SHALL keep the compression and flush the encoder.

#### Scenario: Early flush
- **WHEN** a handler writes a partial body and flushes before the minimum size
- **THEN** the response is identity and later writes stay identity

#### Scenario: Flush after compression started
- **WHEN** a handler writes more than the minimum size and then flushes
- **THEN** the written bytes are decodable with the selected encoding and later
  writes continue in the same encoding

### Requirement: Configuration
The middleware SHALL provide options for enablement, minimum size, content-type
allowlist, gzip level, brotli quality, zstd level, and zstd window size, with
defaults that do not dominate handler cost. `STARGO_COMPRESSION` SHALL enable or
disable the middleware and `STARGO_COMPRESSION_MIN_SIZE` SHALL set the minimum
size when no explicit option overrides them.

#### Scenario: Explicit enable beats environment
- **WHEN** `STARGO_COMPRESSION=0` and the application enables compression
  explicitly
- **THEN** the middleware compresses eligible responses

#### Scenario: Environment disables
- **WHEN** `STARGO_COMPRESSION=0` and no explicit enable option is passed
- **THEN** the middleware passes responses through unchanged

#### Scenario: Custom allowlist
- **WHEN** the application replaces the content-type allowlist with
  `application/octet-stream`
- **THEN** an octet-stream response is compressed and HTML is not

#### Scenario: Invalid level
- **WHEN** the application passes a level outside the encoder's supported range
- **THEN** the middleware uses the default level instead of failing at request
  time
