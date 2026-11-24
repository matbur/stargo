# Spec Delta

## Purpose

Defines the Server-Sent Events response used to push HTML and signals to a Datastar client, including event encoding, headers, flushing, lifecycle rules, compression, and resume-cursor parsing.

## ADDED Requirements

### Requirement: Resume cursor parsing
The package SHALL parse the `Last-Event-ID` request header as a numeric relay cursor and report whether the request carries a usable one.

#### Scenario: Header present
- **WHEN** a request carries `Last-Event-ID: 42`
- **THEN** parsing returns cursor `42` and `true`

#### Scenario: Header absent
- **WHEN** a request carries no `Last-Event-ID` header
- **THEN** parsing returns `false` and writes no error

#### Scenario: Malformed header
- **WHEN** the header is empty, `0`, negative, or not a decimal number
- **THEN** parsing returns `false`, so the caller starts without replay
