// Package app wires the runnable counter application used by examples/hello.
package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/matbur/stargo"
	"github.com/matbur/stargo/debug"
	"github.com/matbur/stargo/filesystem"
	"github.com/matbur/stargo/relay"
	"github.com/matbur/stargo/route"
	"github.com/matbur/stargo/signals"
	"github.com/matbur/stargo/sse"
)

// Routes declared once and used for registration, span names, and links.
var (
	Home     = route.Get("/")
	Live     = route.Get("/live")
	Progress = route.Get("/progress")
	Command  = route.Post("/command")
	Tenant   = route.Get("//{tenant}.example.test/tenant/{id}")
)

// Subject is the relay subject carrying counter values.
const Subject = "counter"

// stylesheet reloads style.css from this package's source directory, so a local
// edit shows up on the next request without a rebuild. A real application takes
// the root from configuration instead of the source location.
var stylesheet = filesystem.ReloadOnChange(exampleDir(), "style.css", func(data []byte) (string, error) {
	return string(data), nil
})

func exampleDir() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "."
	}
	return filepath.Dir(file)
}

// New returns the example application.
func New(opts ...stargo.Option) *stargo.App {
	policy := stargo.DefaultRequestPolicy()
	policy.MaxBodyBytes = 1 << 20
	app := stargo.New(append([]stargo.Option{stargo.WithRequestPolicy(policy)}, opts...)...)
	hub := relay.New[int64]()
	var count atomic.Int64

	app.Handle(Home, func(c *stargo.Ctx) error {
		style, err := stylesheet.Load()
		if err != nil {
			return err
		}
		return c.HTML(Page(count.Load(), Live.Href(), Progress.Href(), style))
	})
	app.Handle(Live, live(hub, &count))
	app.Handle(Progress, progress)
	app.Handle(Command, command(hub, &count), noStore)
	app.Handle(Tenant, tenant)

	// Streamed responses must not be cached. The scope covers every route under
	// /progress, while noStore on the command route shows a per-route
	// middleware.
	app.UseAt("/progress", noStore)

	// Compress whole responses. This page is small, so the example lowers the
	// minimum size; a real application keeps the default. Compression is
	// registered before the inspector so it sees the final body.
	app.Use(stargo.Compress(stargo.CompressionMinSize(512)))

	// Start with STARGO_DEBUG=1 to show the overlay over each HTML response.
	inspector := debug.New(
		debug.WithRoutes(app.Routes),
		debug.WithRelay(hub.Subjects),
	)
	app.Use(inspector.Middleware)
	return app
}

func live(hub *relay.Relay[int64], count *atomic.Int64) stargo.Handler {
	return func(c *stargo.Ctx) error {
		stream, err := c.Stream()
		if err != nil {
			return err
		}
		ctx := c.R.Context()

		subscription, err := hub.Subscribe(ctx, Subject)
		if err != nil {
			return err
		}
		defer subscription.Close()

		if err := stream.PatchElements(
			Counter(count.Load()),
			sse.WithSelector("#counter"),
			sse.WithMode(sse.ModeOuter),
		); err != nil {
			return nil // the client is already gone
		}

		// Heartbeat so proxies do not close an idle stream. The stream mutex
		// serializes this goroutine with the patch loop.
		done := make(chan struct{})
		defer close(done)
		go func() {
			ticker := time.NewTicker(15 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-done:
					return
				case <-ticker.C:
					if err := stream.Ping(""); err != nil {
						return
					}
				}
			}
		}()

		for {
			_, value, err := subscription.Next(ctx)
			if err != nil {
				if errors.Is(err, context.Canceled) || errors.Is(err, relay.ErrClosed) {
					return nil
				}
				return err
			}
			if err := stream.PatchElements(
				Counter(value),
				sse.WithSelector("#counter"),
				sse.WithMode(sse.ModeOuter),
			); err != nil {
				return nil // disconnected; the span records request.client_left
			}
		}
	}
}

func progress(c *stargo.Ctx) error {
	writer := c.StreamWriter()
	writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
	for _, line := range []string{"starting\n", "loading assets\n", "ready\n"} {
		if _, err := io.WriteString(writer, line); err != nil {
			return nil // the client is already gone
		}
		if err := writer.Flush(); err != nil {
			return nil // the client is already gone
		}
		select {
		case <-c.R.Context().Done():
			return nil
		case <-time.After(100 * time.Millisecond):
		}
	}
	return writer.Close()
}

// tenant answers a host-qualified route. The tenant and room values come from
// the host and path placeholders declared on the Tenant handle.
func tenant(c *stargo.Ctx) error {
	return c.Text("tenant " + c.R.PathValue("tenant") + ", room " + c.R.PathValue("id"))
}

func command(hub *relay.Relay[int64], count *atomic.Int64) stargo.Handler {
	return func(c *stargo.Ctx) error {
		if _, err := signals.Read(c.R); err != nil {
			if errors.Is(err, signals.ErrTooLarge) {
				return stargo.NewHTTPError(http.StatusRequestEntityTooLarge, "signals too large")
			}
			return stargo.NewHTTPError(http.StatusBadRequest, "invalid signals")
		}
		value := count.Add(1)
		hub.Publish(Subject, value)
		return c.NoContent()
	}
}

// noStore marks a response as uncacheable. It is used as scoped middleware for
// the progressive route and as route middleware for the command.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
