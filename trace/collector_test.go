package trace_test

import (
	"bufio"
	"bytes"
	"sync"
	"testing"

	"github.com/matbur/stargo/trace"
)

func TestCollectorRecordsSynchronously(t *testing.T) {
	t.Parallel()

	collector := trace.NewCollector()
	tracer := trace.New(trace.Collect(collector))
	t.Cleanup(func() { _ = tracer.Close() })

	root := tracer.Start("root", "request")
	if root == nil {
		t.Fatal("Start() returned nil")
	}
	child, err := root.Step("child")
	if err != nil {
		t.Fatalf("Step() error = %v", err)
	}
	child.Attr("key", "value")
	child.Event("event", map[string]any{"n": 1})
	child.End()

	if got := len(collector.Records()); got != 1 {
		t.Fatalf("records after child End = %d, want 1", got)
	}
	root.End()

	records := collector.Records()
	if len(records) != 2 {
		t.Fatalf("records = %d, want 2", len(records))
	}
	if records[0].Name != "child" || records[1].Name != "root" {
		t.Fatalf("completion order = %q, %q", records[0].Name, records[1].Name)
	}
	if records[0].ParentID != records[1].SpanID {
		t.Fatalf("child parent = %q, root span = %q", records[0].ParentID, records[1].SpanID)
	}
	if records[0].TraceID != records[1].TraceID {
		t.Fatalf("trace ids differ: %q, %q", records[0].TraceID, records[1].TraceID)
	}
	if records[0].Attributes["key"] != "value" {
		t.Fatalf("attributes = %+v", records[0].Attributes)
	}
	if len(records[0].Events) != 1 || records[0].Events[0].Name != "event" {
		t.Fatalf("events = %+v", records[0].Events)
	}
}

func TestCollectorDoesNotCreateNDJSON(t *testing.T) {
	t.Parallel()

	collector := trace.NewCollector()
	tracer := trace.New(trace.Collect(collector))
	span := tracer.Start("root", "request")
	span.End()
	if got := len(collector.Records()); got != 1 {
		t.Fatalf("records = %d, want 1", got)
	}
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if got := len(collector.Records()); got != 1 {
		t.Fatalf("records after close = %d, want 1", got)
	}
}

func TestCollectorResetAndClose(t *testing.T) {
	t.Parallel()

	collector := trace.NewCollector()
	tracer := trace.New(trace.Collect(collector))
	t.Cleanup(func() { _ = tracer.Close() })

	span := tracer.Start("first", "request")
	span.End()
	if got := len(collector.Records()); got != 1 {
		t.Fatalf("records = %d, want 1", got)
	}

	collector.Reset()
	if got := len(collector.Records()); got != 0 {
		t.Fatalf("records after Reset = %d, want 0", got)
	}

	span = tracer.Start("second", "request")
	span.End()
	if got := len(collector.Records()); got != 1 {
		t.Fatalf("records after Reset and End = %d, want 1", got)
	}

	if err := collector.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	span = tracer.Start("third", "request")
	span.End()
	if got := len(collector.Records()); got != 1 {
		t.Fatalf("records after collector close = %d, want 1", got)
	}
	if got := tracer.DroppedSpans(); got != 1 {
		t.Fatalf("DroppedSpans() = %d, want 1", got)
	}
}

func TestCollectorWithDestination(t *testing.T) {
	t.Parallel()

	buffer := &bytes.Buffer{}
	collector := trace.NewCollector()
	tracer := trace.New(
		trace.Collect(collector),
		trace.Destination(buffer),
		trace.BatchSize(1),
	)
	span := tracer.Start("root", "request")
	span.End()

	if got := len(collector.Records()); got != 1 {
		t.Fatalf("collector records = %d, want 1", got)
	}
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	scanner := bufio.NewScanner(bytes.NewReader(buffer.Bytes()))
	lines := 0
	for scanner.Scan() {
		if len(bytes.TrimSpace(scanner.Bytes())) > 0 {
			lines++
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan destination: %v", err)
	}
	if lines != 1 {
		t.Fatalf("destination lines = %d, want 1", lines)
	}
}

func TestCollectorRecordsAreCopies(t *testing.T) {
	t.Parallel()

	collector := trace.NewCollector()
	tracer := trace.New(trace.Collect(collector))
	t.Cleanup(func() { _ = tracer.Close() })

	span := tracer.Start("root", "request")
	span.Attr("key", "value")
	span.Event("event", map[string]any{"n": 1})
	span.End()

	records := collector.Records()
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1", len(records))
	}
	records[0].Attributes["key"] = "changed"
	records[0].Events[0].Name = "changed"
	records[0].Events[0].Attributes["n"] = 2

	again := collector.Records()
	if got := again[0].Attributes["key"]; got != "value" {
		t.Fatalf("attribute after caller mutation = %v, want value", got)
	}
	if got := again[0].Events[0].Name; got != "event" {
		t.Fatalf("event name after caller mutation = %q, want event", got)
	}
	if got := again[0].Events[0].Attributes["n"]; got != 1 {
		t.Fatalf("event attribute after caller mutation = %v, want 1", got)
	}
}

func TestCollectorRecordsDuringFinishes(t *testing.T) {
	t.Parallel()

	const requests = 32

	collector := trace.NewCollector()
	tracer := trace.New(trace.Collect(collector))
	t.Cleanup(func() { _ = tracer.Close() })

	var wait sync.WaitGroup
	for range requests {
		wait.Add(1)
		go func() {
			defer wait.Done()
			span := tracer.Start("root", "request")
			span.End()
		}()
	}
	for range requests * 4 {
		collector.Records()
	}
	wait.Wait()

	if got := len(collector.Records()); got != requests {
		t.Fatalf("records = %d, want %d", got, requests)
	}
}

func TestCollectorConcurrentFinishes(t *testing.T) {
	t.Parallel()

	const requests = 64

	collector := trace.NewCollector()
	tracer := trace.New(trace.Collect(collector))
	t.Cleanup(func() { _ = tracer.Close() })

	var wait sync.WaitGroup
	for range requests {
		wait.Add(1)
		go func() {
			defer wait.Done()
			span := tracer.Start("root", "request")
			span.Attr("worker", true)
			span.End()
		}()
	}
	wait.Wait()

	if got := len(collector.Records()); got != requests {
		t.Fatalf("records = %d, want %d", got, requests)
	}
}
