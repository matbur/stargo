package trace

import (
	"bytes"
	"testing"
)

func TestFromEnvTTY(t *testing.T) {
	clearTracingEnv(t)
	t.Setenv("STARGO_TRACE_TTY", "1")
	t.Setenv("STARGO_TRACE_TTY_COLOR", "0")
	t.Setenv("STARGO_TRACE_TTY_VERBOSE", "1")
	t.Setenv("STARGO_TRACE_TTY_ATTRS", "http.status, custom ")
	t.Setenv("STARGO_TRACE_TTY_WIDTH", "40")

	tracer := FromEnv()
	if tracer == nil {
		t.Fatal("FromEnv() returned nil")
	}
	defer func() { _ = tracer.Close() }()

	if len(tracer.sinks) != 1 {
		t.Fatalf("sinks = %d, want 1", len(tracer.sinks))
	}
	sink, ok := tracer.sinks[0].(*ttySink)
	if !ok {
		t.Fatalf("sink type = %T, want *ttySink", tracer.sinks[0])
	}
	if sink.color {
		t.Fatal("color = true, want false")
	}
	if !sink.verbose {
		t.Fatal("verbose = false, want true")
	}
	if len(sink.attrs) != 2 || sink.attrs[0] != "http.status" || sink.attrs[1] != "custom" {
		t.Fatalf("attrs = %v", sink.attrs)
	}
	if sink.width != 40 {
		t.Fatalf("width = %d", sink.width)
	}
}

func TestFromEnvTTYDisabled(t *testing.T) {
	clearTracingEnv(t)
	t.Setenv("STARGO_TRACE_TTY", "0")

	if tracer := FromEnv(); tracer != nil {
		_ = tracer.Close()
		t.Fatal("FromEnv() returned a tracer with the TTY destination disabled")
	}
}

func TestFromEnvTTYInvalidValue(t *testing.T) {
	clearTracingEnv(t)
	t.Setenv("STARGO_TRACE_TTY", "banana")

	if tracer := FromEnv(); tracer != nil {
		_ = tracer.Close()
		t.Fatal("FromEnv() enabled the TTY destination for an invalid value")
	}
}

func TestFromEnvTTYAddsToFileTracing(t *testing.T) {
	clearTracingEnv(t)
	path := t.TempDir() + "/trace.ndjson"
	t.Setenv("TRACE", path)
	t.Setenv("STARGO_TRACE_TTY", "1")

	tracer := FromEnv()
	if tracer == nil {
		t.Fatal("FromEnv() returned nil")
	}
	defer func() { _ = tracer.Close() }()

	if len(tracer.sinks) != 2 {
		t.Fatalf("sinks = %d, want 2", len(tracer.sinks))
	}
	var writerSink, ttySinkFound bool
	for _, sink := range tracer.sinks {
		switch sink.(type) {
		case *writer:
			writerSink = true
		case *ttySink:
			ttySinkFound = true
		}
	}
	if !writerSink || !ttySinkFound {
		t.Fatalf("sinks = %T, want a writer and a TTY sink", tracer.sinks)
	}
}

func TestFromEnvTTYExplicitOptionWins(t *testing.T) {
	clearTracingEnv(t)
	t.Setenv("STARGO_TRACE_TTY", "1")
	t.Setenv("STARGO_TRACE_TTY_ATTRS", "from-env")
	t.Setenv("STARGO_TRACE_TTY_WIDTH", "40")

	var buf bytes.Buffer
	tracer := FromEnv(TTY(&buf, TTYAttributes("explicit"), TTYMaxWidth(80)))
	if tracer == nil {
		t.Fatal("FromEnv() returned nil")
	}
	defer func() { _ = tracer.Close() }()

	if len(tracer.sinks) != 1 {
		t.Fatalf("sinks = %d, want 1", len(tracer.sinks))
	}
	sink, ok := tracer.sinks[0].(*ttySink)
	if !ok {
		t.Fatalf("sink type = %T, want *ttySink", tracer.sinks[0])
	}
	if len(sink.attrs) != 1 || sink.attrs[0] != "explicit" {
		t.Fatalf("attrs = %v", sink.attrs)
	}
	if sink.width != 80 {
		t.Fatalf("width = %d", sink.width)
	}
	if sink.color {
		t.Fatal("color = true for a bytes.Buffer writer")
	}
}

func TestFromEnvTTYDoesNotChangeFileTracing(t *testing.T) {
	clearTracingEnv(t)
	path := t.TempDir() + "/trace.ndjson"
	t.Setenv("TRACE", path)

	tracer := FromEnv()
	if tracer == nil {
		t.Fatal("FromEnv() returned nil")
	}
	if len(tracer.sinks) != 1 {
		t.Fatalf("sinks = %d, want 1", len(tracer.sinks))
	}
	if _, ok := tracer.sinks[0].(*writer); !ok {
		t.Fatalf("sink type = %T, want *writer", tracer.sinks[0])
	}
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}
