package request_test

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	requestbody "github.com/matbur/stargo/internal/request"
)

func TestLimitUnderMax(t *testing.T) {
	t.Parallel()

	body := requestbody.Limit(io.NopCloser(strings.NewReader("hello")), 5, 0)
	defer body.Close()

	got, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if string(got) != "hello" {
		t.Fatalf("ReadAll() = %q, want hello", got)
	}
}

func TestLimitOverMax(t *testing.T) {
	t.Parallel()

	body := requestbody.Limit(io.NopCloser(strings.NewReader("hello")), 4, 0)
	defer body.Close()

	got, err := io.ReadAll(body)
	if !errors.Is(err, requestbody.ErrTooLarge) {
		t.Fatalf("ReadAll() error = %v, want ErrTooLarge", err)
	}
	if len(got) != 4 {
		t.Fatalf("ReadAll() read %d bytes, want 4", len(got))
	}
	if string(got) != "hell" {
		t.Fatalf("ReadAll() = %q, want hell", got)
	}
}

func TestLimitTimeout(t *testing.T) {
	t.Parallel()

	reader, writer := io.Pipe()
	defer writer.Close()

	body := requestbody.Limit(reader, 1024, 20*time.Millisecond)
	defer body.Close()

	start := time.Now()
	_, err := io.ReadAll(body)
	if !errors.Is(err, requestbody.ErrTimeout) {
		t.Fatalf("ReadAll() error = %v, want ErrTimeout", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("ReadAll() waited %v, want the body timeout", elapsed)
	}
}

func TestMaxBodyContext(t *testing.T) {
	t.Parallel()

	if _, ok := requestbody.MaxBody(t.Context()); ok {
		t.Fatal("MaxBody() reported a limit for an empty context")
	}

	ctx := requestbody.WithMaxBody(t.Context(), 4096)
	got, ok := requestbody.MaxBody(ctx)
	if !ok || got != 4096 {
		t.Fatalf("MaxBody() = %d, %v, want 4096, true", got, ok)
	}
}
