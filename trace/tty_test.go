package trace

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func newTTYTestTracer(t *testing.T, opts ...TTYOption) (*Tracer, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	options := append([]TTYOption{TTYColor(false)}, opts...)
	tracer := New(TTY(&buf, options...))
	t.Cleanup(func() { _ = tracer.Close() })
	return tracer, &buf
}

func TestTTYNesting(t *testing.T) {
	t.Parallel()

	tracer, buf := newTTYTestTracer(t)
	root := tracer.Start("GET /", "request")
	root.Attr("http.status", 200)

	first, err := root.Step("db.load")
	if err != nil {
		t.Fatalf("Step(db.load) error = %v", err)
	}
	inner, err := first.Step("db.query")
	if err != nil {
		t.Fatalf("Step(db.query) error = %v", err)
	}
	inner.End()
	first.End()

	second, err := root.Step("render")
	if err != nil {
		t.Fatalf("Step(render) error = %v", err)
	}
	second.End()
	root.End()

	lines := ttyLines(t, tracer, buf)
	if len(lines) != 4 {
		t.Fatalf("lines = %d, want 4:\n%s", len(lines), strings.Join(lines, "\n"))
	}
	if !strings.Contains(lines[0], "ok  GET /") || !strings.Contains(lines[0], "http.status=200") {
		t.Fatalf("root line = %q", lines[0])
	}
	if !strings.HasPrefix(lines[1], "|-- ") || !strings.Contains(lines[1], "db.load") {
		t.Fatalf("first child line = %q", lines[1])
	}
	if !strings.HasPrefix(lines[2], "|  `-- ") || !strings.Contains(lines[2], "db.query") {
		t.Fatalf("grandchild line = %q", lines[2])
	}
	if !strings.HasPrefix(lines[3], "`-- ") || !strings.Contains(lines[3], "render") {
		t.Fatalf("second child line = %q", lines[3])
	}
}

func TestTTYStatusAndError(t *testing.T) {
	t.Parallel()

	tracer, buf := newTTYTestTracer(t)
	span := tracer.Start("work", "request")
	span.Fail(errors.New("boom"))
	span.End()

	output := ttyOutput(t, tracer, buf)
	if !strings.Contains(output, "ERR work") {
		t.Fatalf("output = %q", output)
	}
	if !strings.Contains(output, `error="boom"`) {
		t.Fatalf("output = %q", output)
	}
}

func TestTTYDurationFormatting(t *testing.T) {
	t.Parallel()

	if got := formatDuration(1_500_000, false); got != "1.5ms" {
		t.Fatalf("formatDuration millis = %q", got)
	}
	if got := formatDuration(1_500, false); got != "1.5us" {
		t.Fatalf("formatDuration ascii micros = %q", got)
	}
	if got := formatDuration(1_500, true); got != "1.5µs" {
		t.Fatalf("formatDuration unicode micros = %q", got)
	}
}

func TestTTYAttributeSelection(t *testing.T) {
	t.Parallel()

	t.Run("default allowlist", func(t *testing.T) {
		t.Parallel()
		tracer, buf := newTTYTestTracer(t)
		span := tracer.Start("default", "request")
		span.Attr("http.status", 200)
		span.Attr("secret", "token")
		span.End()

		output := ttyOutput(t, tracer, buf)
		if !strings.Contains(output, "http.status=200") {
			t.Fatalf("output = %q", output)
		}
		if strings.Contains(output, "secret") {
			t.Fatalf("output leaked an unlisted attribute: %q", output)
		}
	})

	t.Run("verbose", func(t *testing.T) {
		t.Parallel()
		tracer, buf := newTTYTestTracer(t, TTYVerbose(true))
		span := tracer.Start("verbose", "request")
		span.Attr("secret", "token")
		span.End()

		output := ttyOutput(t, tracer, buf)
		if !strings.Contains(output, `secret="token"`) {
			t.Fatalf("output = %q", output)
		}
	})

	t.Run("custom allowlist", func(t *testing.T) {
		t.Parallel()
		tracer, buf := newTTYTestTracer(t, TTYAttributes("secret"))
		span := tracer.Start("custom", "request")
		span.Attr("http.status", 200)
		span.Attr("secret", "token")
		span.End()

		output := ttyOutput(t, tracer, buf)
		if !strings.Contains(output, `secret="token"`) {
			t.Fatalf("output = %q", output)
		}
		if strings.Contains(output, "http.status") {
			t.Fatalf("output kept the default allowlist: %q", output)
		}
	})
}

func TestTTYEvents(t *testing.T) {
	t.Parallel()

	t.Run("compact", func(t *testing.T) {
		t.Parallel()
		tracer, buf := newTTYTestTracer(t)
		span := tracer.Start("eventful", "request")
		span.Event("cache.miss", map[string]any{"key": "a"})
		span.End()

		output := ttyOutput(t, tracer, buf)
		if !strings.Contains(output, "* cache.miss") {
			t.Fatalf("output = %q", output)
		}
		if strings.Contains(output, "key=") {
			t.Fatalf("compact output showed event attributes: %q", output)
		}
	})

	t.Run("verbose", func(t *testing.T) {
		t.Parallel()
		tracer, buf := newTTYTestTracer(t, TTYVerbose(true))
		span := tracer.Start("eventful", "request")
		span.Event("cache.miss", map[string]any{"key": "a"})
		span.End()

		output := ttyOutput(t, tracer, buf)
		if !strings.Contains(output, `key="a"`) {
			t.Fatalf("output = %q", output)
		}
	})
}

func TestTTYASCIIFallback(t *testing.T) {
	t.Parallel()

	tracer, buf := newTTYTestTracer(t)
	root := tracer.Start("root", "request")
	child, err := root.Step("child")
	if err != nil {
		t.Fatalf("Step() error = %v", err)
	}
	child.End()
	root.End()

	output := ttyOutput(t, tracer, buf)
	if strings.Contains(output, "\x1b[") {
		t.Fatalf("ASCII output contains an escape sequence: %q", output)
	}
	if !strings.Contains(output, "ok  root") {
		t.Fatalf("output = %q", output)
	}
	if !strings.Contains(output, "`-- ") || !strings.Contains(output, "child") {
		t.Fatalf("output = %q", output)
	}
}

func TestTTYForcedColor(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	tracer := New(TTY(&buf, TTYColor(true)))
	t.Cleanup(func() { _ = tracer.Close() })

	root := tracer.Start("root", "request")
	child, err := root.Step("child")
	if err != nil {
		t.Fatalf("Step() error = %v", err)
	}
	child.End()
	root.End()

	output := ttyOutput(t, tracer, &buf)
	if !strings.Contains(output, "\x1b[32m") || !strings.Contains(output, "✓") {
		t.Fatalf("output has no green status: %q", output)
	}
	if !strings.Contains(output, "└─ ") {
		t.Fatalf("output has no Unicode branch: %q", output)
	}
}

func TestTTYMaxWidth(t *testing.T) {
	t.Parallel()

	tracer, buf := newTTYTestTracer(t, TTYMaxWidth(20))
	span := tracer.Start("a-very-long-span-name-that-does-not-fit", "request")
	span.End()

	output := ttyOutput(t, tracer, buf)
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if len([]rune(line)) > 20 {
			t.Fatalf("line exceeds width: %q", line)
		}
	}
	if !strings.HasSuffix(strings.TrimSpace(output), "...") {
		t.Fatalf("output = %q", output)
	}
}

func TestTTYUnknownAndLateParent(t *testing.T) {
	t.Parallel()

	t.Run("late parent", func(t *testing.T) {
		t.Parallel()
		tracer, buf := newTTYTestTracer(t)
		root := tracer.Start("root", "request")
		child, err := root.Step("child")
		if err != nil {
			t.Fatalf("Step() error = %v", err)
		}
		root.End()
		child.End()

		output := ttyOutput(t, tracer, buf)
		if !strings.Contains(output, "child") || !strings.Contains(output, "parent=") {
			t.Fatalf("output = %q", output)
		}
	})

	t.Run("pending on close", func(t *testing.T) {
		t.Parallel()
		tracer, buf := newTTYTestTracer(t)
		root := tracer.Start("root", "request")
		child, err := root.Step("pending")
		if err != nil {
			t.Fatalf("Step() error = %v", err)
		}
		child.End()

		output := ttyOutput(t, tracer, buf)
		if !strings.Contains(output, "pending") || !strings.Contains(output, "parent=") {
			t.Fatalf("output = %q", output)
		}
	})
}

func TestTTYBoundedPending(t *testing.T) {
	t.Parallel()

	tracer, buf := newTTYTestTracer(t)
	root := tracer.Start("root", "request")
	for index := 0; index < maxPendingSpans+5; index++ {
		child, err := root.Step(fmt.Sprintf("span-%d", index))
		if err != nil {
			t.Fatalf("Step(%d) error = %v", index, err)
		}
		child.End()
	}

	output := ttyOutput(t, tracer, buf)
	if got := strings.Count(output, "parent="); got < 1 {
		t.Fatalf("overflow output has no fallback note: %q", output)
	}
	if got := strings.Count(output, "span-"); got < maxPendingSpans {
		t.Fatalf("rendered %d spans, want at least %d", got, maxPendingSpans)
	}
}

func TestTTYBoundedTraces(t *testing.T) {
	t.Parallel()

	tracer, buf := newTTYTestTracer(t)
	total := maxPendingTraces + 5
	for index := 0; index < total; index++ {
		root := tracer.Start(fmt.Sprintf("root-%d", index), "request")
		child, err := root.Step(fmt.Sprintf("child-%d", index))
		if err != nil {
			t.Fatalf("Step(%d) error = %v", index, err)
		}
		child.End()
	}

	output := ttyOutput(t, tracer, buf)
	for index := 0; index < total; index++ {
		name := fmt.Sprintf("child-%d ", index)
		if got := strings.Count(output, name); got != 1 {
			t.Fatalf("%s rendered %d times, want 1", name, got)
		}
	}
}

func TestTTYConcurrentFinishes(t *testing.T) {
	t.Parallel()

	tracer, buf := newTTYTestTracer(t)
	const count = 32

	var group sync.WaitGroup
	for index := 0; index < count; index++ {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			root := tracer.Start(fmt.Sprintf("root-%02d", index), "request")
			child, err := root.Step(fmt.Sprintf("child-%02d", index))
			if err != nil {
				return
			}
			child.End()
			root.End()
		}(index)
	}
	group.Wait()

	output := ttyOutput(t, tracer, buf)
	for index := 0; index < count; index++ {
		if got := strings.Count(output, fmt.Sprintf("root-%02d ", index)); got != 1 {
			t.Fatalf("root-%02d rendered %d times", index, got)
		}
	}
	if dropped := tracer.DroppedSpans(); dropped != 0 {
		t.Fatalf("DroppedSpans() = %d", dropped)
	}
}

type blockingWriter struct {
	release chan struct{}
	once    sync.Once
	mu      sync.Mutex
	buf     bytes.Buffer
}

func (w *blockingWriter) Write(data []byte) (int, error) {
	w.once.Do(func() { <-w.release })
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(data)
}

func TestTTYSlowWriterDoesNotBlock(t *testing.T) {
	t.Parallel()

	writer := &blockingWriter{release: make(chan struct{})}
	tracer := New(TTY(writer, TTYColor(false)), QueueSize(2))

	started := time.Now()
	for index := 0; index < 50; index++ {
		span := tracer.Start(fmt.Sprintf("slow-%d", index), "request")
		span.End()
	}
	elapsed := time.Since(started)
	if elapsed > 500*time.Millisecond {
		t.Fatalf("span completion took %s with a blocked writer", elapsed)
	}
	if dropped := tracer.DroppedSpans(); dropped == 0 {
		t.Fatal("DroppedSpans() = 0, want dropped spans")
	}

	close(writer.release)
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}

func TestTTYOnlyDoesNotOpenDefaultFile(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	tracer := New(TTY(&buf))
	t.Cleanup(func() { _ = tracer.Close() })
	if len(tracer.sinks) != 1 {
		t.Fatalf("sinks = %d, want 1", len(tracer.sinks))
	}
	if _, ok := tracer.sinks[0].(*ttySink); !ok {
		t.Fatalf("sink type = %T, want *ttySink", tracer.sinks[0])
	}
}

func TestTTYSanitizesControlCharacters(t *testing.T) {
	t.Parallel()

	tracer, buf := newTTYTestTracer(t, TTYVerbose(true))
	span := tracer.Start("root\x1b[31m\nPWN", "request")
	span.Attr("key\x1b]0;title\x07", "value\x1b[2J")
	span.Event("event\x1b[31m", map[string]any{"event.key\x1b[0m": "event.value\x1b[2J"})
	span.End()

	output := ttyOutput(t, tracer, buf)
	if strings.ContainsAny(output, "\x1b\x07\r") {
		t.Fatalf("output contains a raw terminal control character: %q", output)
	}
	if strings.Contains(output, "\nPWN") {
		t.Fatalf("span name injected a new line: %q", output)
	}
	if !strings.Contains(output, `\x1b[31m`) {
		t.Fatalf("output does not show the escaped span name: %q", output)
	}
	if !strings.Contains(output, `key\x1b]0;title\x07`) {
		t.Fatalf("output does not show the escaped attribute key: %q", output)
	}
	if !strings.Contains(output, `"value\x1b[2J"`) {
		t.Fatalf("output does not show the escaped attribute value: %q", output)
	}
	if !strings.Contains(output, `event\x1b[31m`) {
		t.Fatalf("output does not show the escaped event name: %q", output)
	}
}

func TestTTYWidthIgnoresANSISequences(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	tracer := New(TTY(&buf, TTYColor(true), TTYMaxWidth(20)))
	t.Cleanup(func() { _ = tracer.Close() })

	span := tracer.Start("a-very-long-span-name-that-does-not-fit", "request")
	span.End()

	output := ttyOutput(t, tracer, &buf)
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if width := visibleWidth(line); width > 20 {
			t.Fatalf("visible width = %d, want at most 20: %q", width, line)
		}
		if !strings.Contains(line, "\x1b[32m") {
			t.Fatalf("line lost the color prefix: %q", line)
		}
	}
}

func TestTTYCloseWhileSpansArrive(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	tracer := New(TTY(&buf, TTYColor(false)), QueueSize(4))
	const count = 64

	var group sync.WaitGroup
	started := make(chan struct{})
	for index := 0; index < count; index++ {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			<-started
			span := tracer.Start(fmt.Sprintf("racing-%02d", index), "request")
			if span != nil {
				span.End()
			}
		}(index)
	}
	close(started)
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	group.Wait()
	if err := tracer.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
}

func ttyOutput(t *testing.T, tracer *Tracer, buf *bytes.Buffer) string {
	t.Helper()
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	return buf.String()
}

func ttyLines(t *testing.T, tracer *Tracer, buf *bytes.Buffer) []string {
	t.Helper()
	output := strings.TrimSpace(ttyOutput(t, tracer, buf))
	if output == "" {
		t.Fatal("TTY output is empty")
	}
	return strings.Split(output, "\n")
}
