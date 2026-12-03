// Package trace records request spans and exports them.
//
// Tracing is off by default. When enabled, every request is a span in a tree
// identified by trace_id and parent_id.
//
// Destinations include:
//
//   - newline-delimited JSON written to a file, stdout, or an io.Writer;
//   - a live terminal tree rendered by TTY, with color and an ASCII fallback;
//   - a queryable SQL table supplied by the caller through SQLStore;
//   - OTLP/HTTP JSON sent to an OpenTelemetry collector.
//
// A tracer may use several at once. Finished spans are batched through bounded
// queues, so a slow destination never blocks a handler.
//
// SQLStore accepts a caller-owned *sql.DB, so the framework module does not
// depend on a database driver.
// It creates its table with EnsureSchema and inserts spans in bounded batches.
// The default table, stargo_spans, stores span_id, trace_id, parent_id, name,
// kind, status, error, start_ns, end_ns, duration_ns, and attributes and events
// as JSON text.
// RecentTraces and SpansForTrace cover the two common queries; the README shows
// the equivalent SQL for a recent trace and a span tree join:
//
//	SELECT trace_id, MIN(start_ns), MAX(end_ns), COUNT(*)
//	FROM stargo_spans GROUP BY trace_id ORDER BY MIN(start_ns) DESC LIMIT 20;
//
//	SELECT child.name, child.duration_ns / 1e6 AS ms, parent.name AS parent
//	FROM stargo_spans AS child
//	LEFT JOIN stargo_spans AS parent ON parent.span_id = child.parent_id
//	WHERE child.trace_id = ? ORDER BY child.start_ns;
//
// The tracer closes a SQL store that was added with SQL. Call SQLStore.Close
// only when a store is built without a tracer.
// Inserts and the query helpers use ? placeholders, so the destination targets
// drivers that accept them, such as SQLite and MySQL.
//
// TTY buffers each trace until its root span finishes, then renders completed
// children under their parent.
// A rendered line carries a status marker, the name, the duration, selected
// attributes in brackets, and an optional error.
// Events follow on indented lines with a timestamp relative to the span start.
// A span whose parent is unknown, or that ends after its parent was rendered,
// prints at the root with a parent note instead of being dropped.
// Span names, attribute keys and values, and event names are escaped, so span
// data cannot inject terminal control sequences or extra lines.
// STARGO_TRACE_TTY and the accompanying STARGO_TRACE_TTY_* variables enable the
// destination without changing the file or OTLP configuration.
//
// A request with a valid W3C traceparent continues that trace, and handlers can
// inject the active context into outgoing requests with Inject. When tracing is
// enabled, the framework also writes the active request span's traceparent on
// the response, including custom error pages and unmatched requests. Sampling
// controls export only: ids remain available for propagation, so a sampled-out
// response carries the sampled flag clear instead of no header.
//
// Local NDJSON keeps full UUID span ids. OTLP uses the full trace id but only
// the last eight bytes of the span id, so a remote parent id in NDJSON is not
// textually identical to the upstream value; trace ids remain comparable.
package trace
