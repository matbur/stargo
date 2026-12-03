package stargotest

import (
	"bytes"
	"reflect"
	"time"
	"uuid"

	"github.com/matbur/stargo/trace"
)

const defaultSpanWait = time.Second

// Tracer records finished spans for assertions in tests.
//
// It wraps a real trace.Tracer backed by an in-process collector, so binding it
// with stargo.WithTracer records the same spans the framework would export. A
// test tracer cannot observe spans that tracing disabled, sampling dropped, or
// a handler never ended.
type Tracer struct {
	tb        TB
	collector *trace.Collector
	tracer    *trace.Tracer
	wait      time.Duration
}

// TracerOption configures a test tracer.
type TracerOption func(*tracerConfig)

type tracerConfig struct {
	wait time.Duration
}

// WithSpanWait sets how long a lookup waits for an expected span to finish.
// A non-positive value keeps the default of one second.
func WithSpanWait(wait time.Duration) TracerOption {
	return func(config *tracerConfig) {
		if wait > 0 {
			config.wait = wait
		}
	}
}

// NewTracer returns a test tracer bound to tb.
//
// Pass Tracer() to stargo.WithTracer. The tracer is closed when the test
// finishes, or earlier through Close.
func NewTracer(tb TB, opts ...TracerOption) *Tracer {
	tb.Helper()

	config := tracerConfig{wait: defaultSpanWait}
	for _, opt := range opts {
		if opt != nil {
			opt(&config)
		}
	}

	collector := trace.NewCollector()
	tracer := &Tracer{
		tb:        tb,
		collector: collector,
		tracer:    trace.New(trace.Collect(collector)),
		wait:      config.wait,
	}
	tb.Cleanup(func() { _ = tracer.Close() })
	return tracer
}

// Tracer returns the underlying tracer for stargo.WithTracer.
func (t *Tracer) Tracer() *trace.Tracer {
	t.tb.Helper()
	return t.tracer
}

// Close stops the tracer and drains its destinations. It is safe to call more
// than once.
func (t *Tracer) Close() error {
	return t.tracer.Close()
}

// Reset removes every recorded span while keeping the tracer usable.
func (t *Tracer) Reset() {
	t.tb.Helper()
	t.collector.Reset()
}

// Spans returns the finished spans recorded so far, in completion order.
func (t *Tracer) Spans() []trace.SpanRecord {
	t.tb.Helper()
	return t.collector.Records()
}

// Span returns the span with the given trace id and span id.
//
// The span id is compared by its low eight bytes, the form used by W3C
// traceparent, so a value from Response.SpanContext works as well as the full
// UUID from a recorded span. The lookup waits up to WithSpanWait for the span to
// finish and fails the test when it does not appear.
func (t *Tracer) Span(traceID, spanID uuid.UUID) trace.SpanRecord {
	t.tb.Helper()

	record, ok := t.waitFor(func(record trace.SpanRecord) bool {
		return spanMatches(record, traceID, spanID)
	})
	if !ok {
		t.tb.Fatalf(
			"stargotest: no finished span with trace id %s and span id %s (recorded %d spans)",
			traceID,
			spanID,
			len(t.collector.Records()),
		)
		return trace.SpanRecord{}
	}
	return record
}

// FindSpan returns the first finished span with name, waiting up to
// WithSpanWait for it to appear. It fails the test when no span matches.
func (t *Tracer) FindSpan(name string) trace.SpanRecord {
	t.tb.Helper()

	spans := t.FindSpans(name)
	if len(spans) == 0 {
		t.tb.Fatalf("stargotest: no finished span named %q (recorded %d spans)", name, len(t.collector.Records()))
		return trace.SpanRecord{}
	}
	return spans[0]
}

// FindSpans returns every finished span with name.
//
// The lookup waits up to WithSpanWait for the first match, then returns the
// matches recorded at that moment.
func (t *Tracer) FindSpans(name string) []trace.SpanRecord {
	t.tb.Helper()

	deadline := time.Now().Add(t.wait)
	for {
		var matches []trace.SpanRecord
		for _, record := range t.collector.Records() {
			if record.Name == name {
				matches = append(matches, record)
			}
		}
		if len(matches) > 0 {
			return matches
		}
		if time.Now().After(deadline) {
			return nil
		}
		time.Sleep(time.Millisecond)
	}
}

// SpanForResponse resolves the recorded server span that produced response.
//
// It reads the response traceparent header and matches the full trace id plus
// the low eight bytes of the span id. It fails the test when the response has no
// valid trace context or the span was not recorded.
func (t *Tracer) SpanForResponse(response *Response) trace.SpanRecord {
	t.tb.Helper()

	if response == nil {
		t.tb.Fatalf("stargotest: SpanForResponse called with a nil response")
		return trace.SpanRecord{}
	}
	context, ok := response.SpanContext()
	if !ok {
		target := "response"
		if response.Request != nil {
			target = response.Request.Method + " " + response.Request.URL.String()
		}
		t.tb.Fatalf("stargotest: %s has no valid traceparent header", target)
		return trace.SpanRecord{}
	}
	return t.Span(context.TraceID, context.SpanID)
}

// Events returns the events recorded on span.
func (t *Tracer) Events(span trace.SpanRecord) []trace.SpanEvent {
	t.tb.Helper()
	if len(span.Events) == 0 {
		return nil
	}
	events := make([]trace.SpanEvent, len(span.Events))
	copy(events, span.Events)
	return events
}

// HasEvent reports whether span recorded an event with name.
func (t *Tracer) HasEvent(span trace.SpanRecord, name string) bool {
	t.tb.Helper()
	for _, event := range span.Events {
		if event.Name == name {
			return true
		}
	}
	return false
}

// HasAttribute reports whether span has key with the expected value.
//
// Comparison uses reflect.DeepEqual. A nil want checks only that the attribute
// exists, whatever its value.
func (t *Tracer) HasAttribute(span trace.SpanRecord, key string, want any) bool {
	t.tb.Helper()
	value, ok := span.Attributes[key]
	if !ok {
		return false
	}
	if want == nil {
		return true
	}
	return reflect.DeepEqual(value, want)
}

func (t *Tracer) waitFor(match func(trace.SpanRecord) bool) (trace.SpanRecord, bool) {
	deadline := time.Now().Add(t.wait)
	for {
		for _, record := range t.collector.Records() {
			if match(record) {
				return record, true
			}
		}
		if time.Now().After(deadline) {
			return trace.SpanRecord{}, false
		}
		time.Sleep(time.Millisecond)
	}
}

func spanMatches(record trace.SpanRecord, traceID, spanID uuid.UUID) bool {
	if record.TraceID != traceID.String() {
		return false
	}
	parsed, err := uuid.Parse(record.SpanID)
	if err != nil {
		return false
	}
	return bytes.Equal(parsed[8:], spanID[8:])
}
