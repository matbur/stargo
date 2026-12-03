# safe-redirects Specification

## Purpose

Validates and percent-encodes redirect and navigation targets so untrusted input cannot escape the intended URL shape.

## Requirements

### Requirement: Redirect target normalization
The package SHALL validate and percent-encode a redirect or navigation target.
It SHALL accept an app-relative path beginning with `/`, a network-path
reference `//host/path` with a non-empty host, and an absolute `http` or
`https` URL with a non-empty host. It SHALL reject an empty target, a bare
relative path, any other scheme, a URL with no host, an ASCII control character,
and a backslash. It SHALL return an error instead of a partial target.

#### Scenario: App-relative path
- **WHEN** the target is `/dashboard`
- **THEN** normalization returns `/dashboard`

#### Scenario: Network-path reference
- **WHEN** the target is `//api.example.com/v1/users`
- **THEN** normalization returns it unchanged

#### Scenario: Absolute http URL
- **WHEN** the target is `https://example.com/rooms/42?tab=members#top`
- **THEN** normalization returns it unchanged

#### Scenario: Encoding
- **WHEN** the target contains a space, a quote, or a non-ASCII character
- **THEN** each unsafe byte is percent-encoded while URL delimiters and an existing `%` escape stay literal

#### Scenario: Control characters
- **WHEN** the target contains CR, LF, another ASCII control character, or a backslash
- **THEN** normalization returns an error and no target

#### Scenario: Bare relative path
- **WHEN** the target is `login`
- **THEN** normalization returns an error

#### Scenario: Non-http scheme
- **WHEN** the target is `javascript:alert(1)`, `data:text/html,x`, or `ftp://example.com/file`
- **THEN** normalization returns an error

#### Scenario: Missing host
- **WHEN** the target is `http://`, `https:///path`, or `//`
- **THEN** normalization returns an error

### Requirement: Redirect and navigation integration
`Ctx.Redirect` and `sse.Stream.Navigate` SHALL pass their target through the
same normalization before writing a `Location` header or a navigation script.
An invalid target SHALL return an error and SHALL NOT start a response or write
an event.

#### Scenario: Encoded redirect location
- **WHEN** a handler redirects to `/a b`
- **THEN** the response has `Location: /a%20b`

#### Scenario: Rejected redirect location
- **WHEN** a handler redirects to a target with CR/LF, a backslash, a non-http(s) scheme, or no leading slash
- **THEN** the redirect helper returns an error and writes no response

#### Scenario: Rejected navigation target
- **WHEN** a stream navigation helper receives a target with CR/LF, a backslash, a non-http(s) scheme, or no leading slash
- **THEN** it returns an error and writes no event

#### Scenario: Shared rules
- **WHEN** the same target is passed to a redirect and to navigation
- **THEN** both accept or reject it for the same reason
