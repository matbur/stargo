# Design

## Route representation

`route.Route` gains one `host` string and keeps `path` as the path template.
`Target()` is `//host+path` for a host-qualified handle and `path` otherwise.
`Pattern()` is the target prefixed with the method when one is present, so span
names and inventory entries stay stable and readable.

`New` splits a target at the first `/` after the leading `//`. A target without
`//` remains hostless. Host labels are parsed separately from path segments:
each label is either a literal, `{name}`, or `{name...}`. A catch-all label is
allowed only as the first label, because it consumes the remaining subdomain
prefix. Exact labels are lowercased; placeholder names keep their case. Host
and path placeholders share one uniqueness check.

## Host matching

The route package exposes `HostMatches(host)` and a `HostPrecedence` value.
Matching lowercases the request host, splits on dots, and walks the template
from left to right. A catch-all consumes all labels that are not needed by the
remaining exact or parameterized labels and must consume at least one. Matched
values are returned by placeholder name.

Precedence is a small integer: exact labels dominate, then parameterized
labels, and a catch-all is always less specific than a route without one.
Registration order breaks ties.

## Dispatch

The application owns a host route group per canonical host template. A group
contains its own `http.ServeMux`, which registers the path part of every route
for that host. This reuses the standard mux for path precedence, method
handling, wildcards, redirects, and path values.

`App.dispatch` first asks the host groups; only when no host route matches the
request path does it fall back to the hostless mux. Groups are tried in this
order:

1. an exact host group,
2. parameterized host groups sorted by precedence,
3. the hostless mux.

The request host is lowercased and stripped of its port with
`net.SplitHostPort`. Host placeholder values are written with
`Request.SetPathValue` before the group mux serves, so handlers read host and
path values through the same API. A placeholder name cannot exist in both the
host and the path.

A host group that matches the host but not the path does not answer the
request; the fallback keeps hostless routes useful for shared pages. Error
handlers stay path-scoped, and a host route that only fails its method falls
through to the same fallback; the change does not add host-scoped middleware
or host-scoped error patterns.

## Link building

Positional values fill host placeholders first and path placeholders second.
Host values are lowercased, rejected when they contain separators, `@`, square
brackets, `?`, `#`, backslash, or whitespace, and percent-encoded per label.
A non-catch-all host value cannot contain a dot. A catch-all host value is
split on dots and each label is encoded separately. The resulting href starts
with `//` so it remains a host-relative URL that a browser resolves against the
current scheme.
