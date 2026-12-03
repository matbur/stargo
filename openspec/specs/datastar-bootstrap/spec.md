# datastar-bootstrap Specification

## Purpose
Defines how Stargo loads the Datastar browser module from the project's pinned CDN URL.

## Requirements

### Requirement: Datastar module script
The package SHALL expose a pinned Datastar browser module URL and a helper that renders a module script tag for it.
The helper SHALL accept an optional source URL so an application can load its own bundle.

#### Scenario: Default module script
- **WHEN** a caller renders the module script helper without a source
- **THEN** the result is a `script` element with `type="module"` and the pinned Datastar CDN URL

#### Scenario: Custom module source
- **WHEN** a caller supplies a source URL
- **THEN** the rendered script uses that URL instead of the pinned default

#### Scenario: Empty module source
- **WHEN** a caller supplies an empty source URL
- **THEN** construction panics with a `datastar:` message

#### Scenario: Pinned version
- **WHEN** the default URL is rendered
- **THEN** it names a fixed Datastar version tag rather than a moving branch
