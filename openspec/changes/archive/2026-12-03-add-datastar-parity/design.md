# Design

## Context

See `proposal.md` for motivation.
The existing package already has one implementation per helper on `Attributes` plus package-level wrappers that call `Default()`.
Actions return strings that become attribute values, and the SSE stream lives in `sse`.
Validation panics with a `datastar:` prefix for programmer errors, while SSE helpers return errors because they also represent request-time failures.
The reference implementation marks some of the requested actions and attributes as Pro, but the roadmap treats them as part of the free parity surface and excludes only `Animate`, `CustomValidity`, and `MatchMedia`.

## Goals / Non-Goals

**Goals:**

- Add the requested free helpers without breaking any existing call.
- Keep the package-level and `Attributes` method split, including custom prefixes.
- Reuse the existing escaping, validation, filter, and JSON helpers.
- Keep output deterministic and byte-identical between page renders and SSE patches.

**Non-Goals:**

- The debug inspector and the Pro attributes `Animate`, `CustomValidity`, and `MatchMedia`.
- Parsing, sandboxing, or rewriting JavaScript expressions.
- A new asset pipeline or a vendored Datastar bundle.
- New third-party dependencies.

## Decisions

### Request detection reads header presence

`IsDatastar(*http.Request) bool` checks `r.Header.Get("Datastar-Request") != ""`.
Header names are case-insensitive through `net/http`, and Datastar sends `true`; checking presence rather than the exact value keeps the helper robust to future protocol values and to proxies that preserve the header.
A nil request returns false so tests and guards do not need a nil check first.

### Bootstrap is a gomponents node

`ModuleScript(src ...string)` renders `h.Script(h.Type("module"), h.Src(url))`.
The default is a `CDNURL` constant pinned to `v1.0.5`, matching the reference package and the chat-room example.
An optional source keeps the helper usable with a self-hosted bundle.
An empty source panics because it would render a script with no target.

### Query parameters are data

`WithQueries(map[string]string)` is an `ActionOption` and has no JavaScript quoting path.
The implementation builds `url.Values`, sorts it through `Encode`, and appends it with `?` or `&` before the path is quoted as a JavaScript string.
This matches the reference behavior and the existing rule that JSON payloads stay data.
The option is available on every fetch verb, including the new `Query` verb.

### Actions keep the existing shape

`Query` reuses `fetchAction`, so it gets the same path quoting, option object, and validation as the other verbs.
`Clipboard` quotes its text with `quoteJSString`; `Intl` treats its value as a trusted expression and quotes the type, string options, and locales; `Fit` accepts only finite bounds.
`Peek`, `SetAll`, and `ToggleAll` are plain action expressions.
`SetAll` and `ToggleAll` reuse `signalFilters` through new `FilterOption` constructors, so include and exclude semantics and validation cannot drift from signal patch filters.

### Public literals use a separate encoder

`Literal(any)` renders data values as JavaScript literals, not JavaScript expressions.
It recurses through maps and slices, sorts map keys, quotes strings with `quoteJSString`, writes finite numbers and booleans directly, and writes `null` for nil.
Unsupported values panic.
This is deliberately separate from `encodeJSObject`, whose string values are raw expressions.

### Timing is one typed value with edge flags

`Timing` holds a duration plus leading and trailing flags.
`Debounce(wait, opts...)` defaults to trailing only and `Throttle(wait, opts...)` defaults to leading only.
`WithLeading`, `WithTrailing`, `WithoutLeading`, and `WithoutTrailing` adjust the flags.
A value with both edges disabled panics because the listener would never run.
The modifier renderer emits the Datastar names: `debounce.<ms>[.leading][.notrailing]` and `throttle.<ms>[.noleading][.trailing]`.
`On` gains `WithDebounceTiming` and `WithThrottleTiming`; the existing duration options remain and now accept edge options.
`OnRaf` and `OnResize` reuse the same renderer.

### Multi-statement composition preserves the current signatures

Changing `On` or `Init` to a variadic `any` signature would make options and expressions indistinguishable and weaken compile-time checks.
Instead, `Effect` becomes variadic because it has no options, and `On` and `Init` gain statement options that append trusted statements after the first expression.
Every helper joins statements with `; ` and rejects an empty final value.
This keeps existing calls unchanged while making multi-statement handlers explicit.

### Attributes follow the existing event and bare patterns

`OnRaf` and `OnResize` return one `Attribute` and use the same modifier-name helper as the other event variants.
`QueryString` returns a bare or valued attribute through the existing `bareNamed` and `named` helpers; its filters use the shared filter object.
`ScrollIntoView` is always bare and validates typed behavior and alignment values before rendering.
`ReplaceURL` and `ViewTransition` are plain valued attributes.
`Signal` uses `encodeJSObject` and `expandSignalPaths` to produce a nested object whose leaf is a parenthesized trusted expression.

### SSE URL replacement mirrors navigation

`ReplaceURL` normalizes and percent-encodes the target through `redirect.Normalize`, marshals it with `encoding/json`, and executes `history.replaceState(history.state, '', <url>);` through `ExecuteScript`.
It does not use a timeout because the replacement should happen with the patch that produced it.
Tests assert the exact event and the no-write behavior for rejected targets.

## Risks / Trade-offs

- Some requested helpers are Pro in the reference.
  The roadmap treats them as part of free parity, so they are implemented but documented as client-bundle-dependent behavior.
- The additional statement option keeps compatibility but is less direct than a variadic statement list.
  It is the only shape that preserves typed options.
- A `queries` option duplicates what a caller can do by building the path.
  It remains useful for handlers that compute query parameters at render time, and it keeps escaping in one place.
