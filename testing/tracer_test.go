package stargotest_test

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/matbur/stargo"
	stargotest "github.com/matbur/stargo/testing"
)

func newTracedApp(t *testing.T) (*stargo.App, *stargotest.Tracer) {
	t.Helper()

	tracer := stargotest.NewTracer(t)
	app := stargo.New(stargo.WithTracer(tracer.Tracer()))
	t.Cleanup(func() { _ = app.Close() })
	return app, tracer
}

func TestTracerRecordsFinishedSpan(t *testing.T) {
	t.Parallel()

	app, tracer := newTracedApp(t)
	app.HandleFunc("GET /rooms/{id}", func(c *stargo.Ctx) error {
		c.Span.Attr("handler", "room")
		c.Span.Event("rendered", map[string]any{"mode": "html"})

		child, err := c.Span.Step("db.load")
		if err != nil {
			return err
		}
		child.Attr("table", "rooms")
		child.Event("query", nil)
		child.End()

		return c.Text("ok")
	})

	client := stargotest.NewClient(t, app)
	client.Get("/rooms/42").AssertStatus(http.StatusOK)

	parent := tracer.FindSpan("GET /rooms/{id}")
	if parent.Status != "ok" {
		t.Fatalf("status = %q, want ok", parent.Status)
	}
	if parent.Kind != "request" {
		t.Fatalf("kind = %q, want request", parent.Kind)
	}
	if !tracer.HasAttribute(parent, "handler", "room") {
		t.Fatalf("attributes = %+v, want handler=room", parent.Attributes)
	}
	if !tracer.HasAttribute(parent, "http.status", http.StatusOK) {
		t.Fatalf("attributes = %+v, want http.status=200", parent.Attributes)
	}
	if tracer.HasAttribute(parent, "handler", "other") {
		t.Fatal("HasAttribute matched a different value")
	}
	if !tracer.HasAttribute(parent, "handler", nil) {
		t.Fatal("HasAttribute with nil want reported a missing key")
	}
	if tracer.HasAttribute(parent, "absent", nil) {
		t.Fatal("HasAttribute with nil want reported an absent key")
	}
	if !tracer.HasEvent(parent, "rendered") {
		t.Fatalf("events = %+v, want rendered", tracer.Events(parent))
	}
	if tracer.HasEvent(parent, "absent") {
		t.Fatal("HasEvent reported an absent event")
	}

	child := tracer.FindSpan("db.load")
	if child.ParentID != parent.SpanID {
		t.Fatalf("child parent = %q, want %q", child.ParentID, parent.SpanID)
	}
	if child.TraceID != parent.TraceID {
		t.Fatalf("child trace = %q, want %q", child.TraceID, parent.TraceID)
	}
	if !tracer.HasAttribute(child, "table", "rooms") {
		t.Fatalf("child attributes = %+v", child.Attributes)
	}
	if !tracer.HasEvent(child, "query") {
		t.Fatalf("child events = %+v", tracer.Events(child))
	}
}

func TestTracerFindByIDAndResponseLink(t *testing.T) {
	t.Parallel()

	app, tracer := newTracedApp(t)
	app.HandleFunc("GET /book/{id}", func(c *stargo.Ctx) error {
		return c.Text("book")
	})

	client := stargotest.NewClient(t, app)
	response := client.Get("/book/7")
	response.AssertStatus(http.StatusOK)

	context, ok := response.SpanContext()
	if !ok {
		t.Fatalf("SpanContext() = false, traceparent = %q", response.Header.Get("traceparent"))
	}
	byID := tracer.Span(context.TraceID, context.SpanID)
	linked := tracer.SpanForResponse(response)
	if byID.SpanID != linked.SpanID {
		t.Fatalf("Span() = %q, SpanForResponse() = %q", byID.SpanID, linked.SpanID)
	}
	if linked.Name != "GET /book/{id}" {
		t.Fatalf("linked span name = %q", linked.Name)
	}
	if strings.TrimSpace(response.Header.Get("traceparent")) == "" {
		t.Fatal("response carries an empty traceparent")
	}
}

func TestTracerMissingSpanFails(t *testing.T) {
	t.Parallel()

	message := captureFailure(t, func(tb stargotest.TB) {
		tracer := stargotest.NewTracer(tb, stargotest.WithSpanWait(time.Millisecond))
		tracer.FindSpan("missing")
	})
	if !strings.Contains(message, `no finished span named "missing"`) {
		t.Fatalf("failure = %q", message)
	}
}

func TestTracerMissingResponseContextFails(t *testing.T) {
	t.Parallel()

	message := captureFailure(t, func(tb stargotest.TB) {
		app := stargo.New(stargo.WithTracer(nil))
		defer func() { _ = app.Close() }()
		client := stargotest.NewClient(tb, app)
		tracer := stargotest.NewTracer(tb)
		tracer.SpanForResponse(client.Get("/"))
	})
	if !strings.Contains(message, "has no valid traceparent header") {
		t.Fatalf("failure = %q", message)
	}
}

func TestTracerReset(t *testing.T) {
	t.Parallel()

	app, tracer := newTracedApp(t)
	app.HandleFunc("GET /", func(c *stargo.Ctx) error {
		return c.Text("ok")
	})

	client := stargotest.NewClient(t, app)
	client.Get("/").AssertStatus(http.StatusOK)
	tracer.FindSpan("GET /")

	tracer.Reset()
	if spans := tracer.Spans(); len(spans) != 0 {
		t.Fatalf("Spans() after Reset = %d, want 0", len(spans))
	}

	client.Get("/").AssertStatus(http.StatusOK)
	tracer.FindSpan("GET /")
	if spans := tracer.Spans(); len(spans) != 1 {
		t.Fatalf("Spans() after second request = %d, want 1", len(spans))
	}
}

func TestTracerCloseIsIdempotent(t *testing.T) {
	t.Parallel()

	tracer := stargotest.NewTracer(t)
	if err := tracer.Close(); err != nil {
		t.Fatalf("first Close() error = %v", err)
	}
	if err := tracer.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
}

func TestTracersAreIndependent(t *testing.T) {
	t.Parallel()

	firstApp, firstTracer := newTracedApp(t)
	firstApp.HandleFunc("GET /first", func(c *stargo.Ctx) error {
		return c.Text("first")
	})
	secondApp, secondTracer := newTracedApp(t)
	secondApp.HandleFunc("GET /second", func(c *stargo.Ctx) error {
		return c.Text("second")
	})

	stargotest.NewClient(t, firstApp).Get("/first").AssertStatus(http.StatusOK)
	stargotest.NewClient(t, secondApp).Get("/second").AssertStatus(http.StatusOK)

	if spans := firstTracer.Spans(); len(spans) != 1 || spans[0].Name != "GET /first" {
		t.Fatalf("first tracer spans = %+v", spans)
	}
	if spans := secondTracer.Spans(); len(spans) != 1 || spans[0].Name != "GET /second" {
		t.Fatalf("second tracer spans = %+v", spans)
	}
}

func TestTracerSpanForNilResponseFails(t *testing.T) {
	t.Parallel()

	message := captureFailure(t, func(tb stargotest.TB) {
		stargotest.NewTracer(tb).SpanForResponse(nil)
	})
	if !strings.Contains(message, "nil response") {
		t.Fatalf("failure = %q", message)
	}
}

func TestTracerConcurrentRequests(t *testing.T) {
	t.Parallel()

	const requests = 16

	app, tracer := newTracedApp(t)
	app.HandleFunc("GET /", func(c *stargo.Ctx) error {
		return c.Text("ok")
	})

	client := stargotest.NewClient(t, app)
	var wait sync.WaitGroup
	for range requests {
		wait.Add(1)
		go func() {
			defer wait.Done()
			client.Get("/").AssertStatus(http.StatusOK)
		}()
	}
	wait.Wait()

	if err := app.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	spans := tracer.Spans()
	if len(spans) != requests {
		t.Fatalf("recorded spans = %d, want %d", len(spans), requests)
	}
	for _, span := range spans {
		if span.Name != "GET /" {
			t.Fatalf("span name = %q", span.Name)
		}
	}
}
