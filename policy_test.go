package stargo

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestDefaultRequestPolicy(t *testing.T) {
	t.Parallel()

	policy := DefaultRequestPolicy()
	if policy.MaxBodyBytes != 10<<20 {
		t.Errorf("MaxBodyBytes = %d, want 10 MiB", policy.MaxBodyBytes)
	}
	if policy.MaxHeaderBytes != 1<<20 {
		t.Errorf("MaxHeaderBytes = %d, want 1 MiB", policy.MaxHeaderBytes)
	}
	if policy.ReadHeaderTimeout != 5*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want 5s", policy.ReadHeaderTimeout)
	}
	if policy.BodyTimeout != 30*time.Second {
		t.Errorf("BodyTimeout = %v, want 30s", policy.BodyTimeout)
	}
	if policy.IdleTimeout != 120*time.Second {
		t.Errorf("IdleTimeout = %v, want 120s", policy.IdleTimeout)
	}
	if policy.ShutdownTimeout != 10*time.Second {
		t.Errorf("ShutdownTimeout = %v, want 10s", policy.ShutdownTimeout)
	}
}

func TestWithRequestPolicyKeepsDefaults(t *testing.T) {
	t.Parallel()

	app := New(WithTracer(nil), WithRequestPolicy(RequestPolicy{MaxBodyBytes: 4096}))
	t.Cleanup(func() { _ = app.Close() })

	if app.policy.MaxBodyBytes != 4096 {
		t.Errorf("MaxBodyBytes = %d, want 4096", app.policy.MaxBodyBytes)
	}
	defaults := DefaultRequestPolicy()
	if app.policy.MaxHeaderBytes != defaults.MaxHeaderBytes {
		t.Errorf("MaxHeaderBytes = %d, want the default", app.policy.MaxHeaderBytes)
	}
	if app.policy.ReadHeaderTimeout != defaults.ReadHeaderTimeout {
		t.Errorf("ReadHeaderTimeout = %v, want the default", app.policy.ReadHeaderTimeout)
	}
	if app.policy.IdleTimeout != defaults.IdleTimeout {
		t.Errorf("IdleTimeout = %v, want the default", app.policy.IdleTimeout)
	}
	if app.policy.ShutdownTimeout != defaults.ShutdownTimeout {
		t.Errorf("ShutdownTimeout = %v, want the default", app.policy.ShutdownTimeout)
	}
	if app.policy.BodyTimeout != 0 {
		t.Errorf("BodyTimeout = %v, want 0 (disabled)", app.policy.BodyTimeout)
	}
}

func TestRequestPolicyNegativePanics(t *testing.T) {
	t.Parallel()

	cases := map[string]RequestPolicy{
		"body bytes":       {MaxBodyBytes: -1},
		"header bytes":     {MaxHeaderBytes: -1},
		"header timeout":   {ReadHeaderTimeout: -1},
		"body timeout":     {BodyTimeout: -1},
		"idle timeout":     {IdleTimeout: -1},
		"shutdown timeout": {ShutdownTimeout: -1},
	}
	for name, policy := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("expected a panic")
				}
			}()
			WithRequestPolicy(policy)
		})
	}
}

func TestDefaultAppUsesDefaultPolicy(t *testing.T) {
	t.Parallel()

	app := New(WithTracer(nil))
	t.Cleanup(func() { _ = app.Close() })

	if app.policy != DefaultRequestPolicy() {
		t.Fatalf("policy = %+v, want the default", app.policy)
	}
}

func TestServePolicyReachesServer(t *testing.T) {
	t.Parallel()

	app := New(
		WithTracer(nil),
		WithRequestPolicy(RequestPolicy{
			MaxBodyBytes:      4096,
			MaxHeaderBytes:    2048,
			ReadHeaderTimeout: 3 * time.Second,
			IdleTimeout:       40 * time.Second,
			ShutdownTimeout:   8 * time.Second,
		}),
	)
	t.Cleanup(func() { _ = app.Close() })
	app.HandleFunc("GET /", func(c *Ctx) error { return c.NoContent() })

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	configured := make(chan *http.Server, 1)
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- app.Serve(ctx, listener,
			ReadHeaderTimeout(2*time.Second),
			Server(func(server *http.Server) { configured <- server }),
		)
	}()

	var server *http.Server
	select {
	case server = <-configured:
	case <-time.After(time.Second):
		t.Fatal("Server option did not reach the server")
	}
	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("Serve() error = %v", err)
	}

	if server.MaxHeaderBytes != 2048 {
		t.Fatalf("MaxHeaderBytes = %d, want 2048", server.MaxHeaderBytes)
	}
	if server.ReadHeaderTimeout != 2*time.Second {
		t.Fatalf("ReadHeaderTimeout = %v, want the 2s option override", server.ReadHeaderTimeout)
	}
	if server.IdleTimeout != 40*time.Second {
		t.Fatalf("IdleTimeout = %v, want 40s", server.IdleTimeout)
	}
}
