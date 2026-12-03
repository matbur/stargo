# Design

## API

Two methods join the existing positional builder:

```go
func (r Route) HrefNamed(pairs ...string) string
func (r Route) URLNamed(pairs ...string) *URL
```

Arguments alternate name and value. A named call is explicit at the call site,
keeps the existing `URL` query and fragment builder, and works for host and path
placeholders without a second value type.

## Validation

`HrefNamed` panics on programmer errors, matching the existing `Href`
contract:

- an odd argument count,
- a name not declared by the host or path template,
- the same name twice,
- a declared placeholder without a value.

The route already rejects duplicate placeholder names at construction, so a
valid handle has a fixed set of required names.

## Implementation

Both builders share the same internal URL assembly. A closure supplies one
escaped value per segment in host-then-path order. Positional `Href` and `URL`
keep their current signatures and behavior. `URLNamed` returns the same
immutable `*URL`, so `Query` and `Fragment` continue to work and `String`
returns the final network-path reference.
