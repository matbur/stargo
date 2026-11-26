# filesystem-helpers Specification

## Purpose

Loads files from a root directory with path containment, reloads them when they
change during development, and exposes the precompressed sibling naming shared
with static asset serving.

## Requirements

### Requirement: Root-confined path resolution

The filesystem helpers SHALL resolve every name relative to a configured root
and SHALL reject absolute names, names whose cleaned form escapes the root, and
paths that escape the root after symlinks are resolved.

#### Scenario: Nested file inside the root
- **WHEN** a name such as `views/index.html` resolves to an existing file under the root
- **THEN** the resolved path is inside the root and the file can be read

#### Scenario: Traversal rejected
- **WHEN** a name is `../secret.txt` or `views/../../secret.txt`
- **THEN** the call fails with the outside-root error and no file is read

#### Scenario: Absolute name rejected
- **WHEN** a name is an absolute path such as `/etc/passwd`
- **THEN** the call fails with the outside-root error

#### Scenario: Symlink escape rejected
- **WHEN** a path inside the root is a symlink that points outside the root
- **THEN** the call fails with the outside-root error

### Requirement: File loading and error classification

The filesystem helpers SHALL load a file's bytes, open it for streaming, and
return a resolved path, and SHALL classify failures as outside the root, not
found, or not readable so callers can distinguish them with `errors.Is`.

#### Scenario: Load bytes
- **WHEN** `Load` is called for an existing regular file
- **THEN** it returns the file contents

#### Scenario: Open for streaming
- **WHEN** `Open` is called for an existing regular file
- **THEN** it returns a reader that yields the file contents and the caller can close it

#### Scenario: Missing file
- **WHEN** the name does not exist under the root
- **THEN** the error wraps the not-found sentinel

#### Scenario: Directory instead of file
- **WHEN** the name resolves to a directory
- **THEN** the error wraps the not-readable sentinel

#### Scenario: Unreadable file
- **WHEN** the file exists but the process lacks read permission
- **THEN** the error wraps the not-readable sentinel

### Requirement: Change-aware reloading

A reloading loader SHALL cache the parsed value and SHALL reparse only when the
file's modification time or size differs from the cached version, so repeated
calls in production do no parsing work.

#### Scenario: Cached between calls
- **WHEN** the loader is called twice and the file has not changed
- **THEN** the parse function runs once and both calls return the same value

#### Scenario: Reload after change
- **WHEN** the file is rewritten with a different modification time or size and the loader is called again
- **THEN** the parse function runs again and the new value is returned

#### Scenario: Parse failure retried
- **WHEN** the parse function returns an error after a change
- **THEN** the loader returns that error and retries the parse on the next call instead of serving the previous value

#### Scenario: Concurrent use
- **WHEN** multiple goroutines call the loader at the same time
- **THEN** calls are serialized and every call observes a complete cached or freshly parsed value

### Requirement: Precompressed variant naming

The filesystem helpers SHALL map between an identity filename and its
precompressed siblings using `.br` for brotli, `.zst` for zstd, and `.gz` for
gzip, in that server preference order.

#### Scenario: Name to sibling
- **WHEN** `app.css` is combined with the brotli encoding
- **THEN** the sibling name is `app.css.br`

#### Scenario: Sibling to encoding
- **WHEN** `app.css.zst` is inspected
- **THEN** the encoding is zstd and the identity name is `app.css`

#### Scenario: Unknown encoding
- **WHEN** a sibling is requested for an encoding that is not brotli, zstd, or gzip
- **THEN** the helper reports that no sibling name exists

### Requirement: Existing variant lookup

The filesystem helpers SHALL report which precompressed siblings of a file
exist and are readable, ordered by server preference, and SHALL surface root
and name errors from the identity name.

#### Scenario: All variants present
- **WHEN** `.br`, `.zst`, and `.gz` siblings exist for a file
- **THEN** the result lists brotli, zstd, and gzip in that order

#### Scenario: Some variants present
- **WHEN** only a `.gz` sibling exists
- **THEN** the result lists only gzip

#### Scenario: No variants
- **WHEN** no precompressed sibling exists
- **THEN** the result is empty

#### Scenario: Unsafe name
- **WHEN** the identity name escapes the root
- **THEN** the lookup fails with the outside-root error instead of returning an empty list
