# Spec Delta

## MODIFIED Requirements

### Requirement: Script, removal, and navigation
The stream SHALL provide helpers to execute developer-authored JavaScript, remove nodes by selector, and navigate the browser. The navigation helper SHALL validate and percent-encode its target and SHALL return an error without writing an event for an unsafe target.

#### Scenario: Execute script
- **WHEN** a script helper is called with auto-remove enabled
- **THEN** a `<script data-effect="el.remove();">` element is appended to `body`

#### Scenario: Remove nodes
- **WHEN** a removal helper is called with a selector
- **THEN** the event contains `data: mode remove` and that selector

#### Scenario: Navigate
- **WHEN** a navigation helper is called with a URL
- **THEN** the event patches `body` with a script that assigns the JSON-escaped, normalized URL to `window.location`

#### Scenario: Encoded navigation target
- **WHEN** a navigation target contains a space or another unsafe character
- **THEN** the script receives the percent-encoded target

#### Scenario: Rejected navigation target
- **WHEN** a navigation helper receives a target with CR/LF, a backslash, a non-http(s) scheme, or no leading slash
- **THEN** it returns an error and writes no event
