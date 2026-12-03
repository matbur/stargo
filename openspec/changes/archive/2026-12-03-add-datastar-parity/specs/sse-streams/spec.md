# sse-streams

## ADDED Requirements

### Requirement: URL replacement
The stream SHALL provide a helper that replaces the current browser URL without a reload or a new history entry.
The helper SHALL validate and percent-encode its target like the navigation helper and SHALL return an error without writing an event for an unsafe target.

#### Scenario: Replace URL
- **WHEN** a URL replacement helper is called with `/search?page=2`
- **THEN** the event patches `body` with a script that calls `history.replaceState` with the JSON-escaped, normalized URL

#### Scenario: Preserved history state
- **WHEN** the replacement script runs
- **THEN** it passes `history.state` so the current entry keeps its state

#### Scenario: Encoded replacement target
- **WHEN** a replacement target contains a space or another unsafe character
- **THEN** the script receives the percent-encoded target

#### Scenario: Rejected replacement target
- **WHEN** a replacement helper receives a target with CR/LF, a backslash, a non-http(s) scheme, or no leading slash
- **THEN** it returns an error and writes no event
