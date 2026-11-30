package stargo

import "time"

// RequestPolicy bounds request bodies, headers, and timeouts for a served
// application.
//
// Use DefaultRequestPolicy and change the fields a deployment needs. Zero keeps
// the default for every field except BodyTimeout, where zero disables the body
// timeout. Negative values panic when the option is created.
type RequestPolicy struct {
	// MaxBodyBytes bounds every request body. Zero means the default.
	MaxBodyBytes int64
	// MaxHeaderBytes bounds request headers. Zero means the default.
	MaxHeaderBytes int
	// ReadHeaderTimeout bounds how long the server waits for headers. Zero
	// means the default.
	ReadHeaderTimeout time.Duration
	// BodyTimeout bounds how long a handler may take to read a body. Zero
	// disables the timeout.
	BodyTimeout time.Duration
	// IdleTimeout bounds how long an idle keep-alive connection stays open.
	// Zero means the default.
	IdleTimeout time.Duration
	// ShutdownTimeout bounds how long shutdown waits for in-flight handlers.
	// Zero means the default.
	ShutdownTimeout time.Duration
}

// DefaultRequestPolicy returns the framework request policy: 10 MiB bodies,
// 1 MiB headers, a 5-second header timeout, a 30-second body timeout, a
// 120-second idle timeout, and a 10-second shutdown drain.
func DefaultRequestPolicy() RequestPolicy {
	return RequestPolicy{
		MaxBodyBytes:      10 << 20,
		MaxHeaderBytes:    1 << 20,
		ReadHeaderTimeout: 5 * time.Second,
		BodyTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
		ShutdownTimeout:   10 * time.Second,
	}
}

// WithRequestPolicy sets the application request policy.
//
// Calling it more than once keeps the last policy.
func WithRequestPolicy(policy RequestPolicy) Option {
	normalized := normalizeRequestPolicy(policy)
	return func(a *App) {
		a.policy = normalized
	}
}

func normalizeRequestPolicy(policy RequestPolicy) RequestPolicy {
	if policy.MaxBodyBytes < 0 ||
		policy.MaxHeaderBytes < 0 ||
		policy.ReadHeaderTimeout < 0 ||
		policy.BodyTimeout < 0 ||
		policy.IdleTimeout < 0 ||
		policy.ShutdownTimeout < 0 {
		panic("stargo: negative request policy value")
	}

	defaults := DefaultRequestPolicy()
	if policy.MaxBodyBytes == 0 {
		policy.MaxBodyBytes = defaults.MaxBodyBytes
	}
	if policy.MaxHeaderBytes == 0 {
		policy.MaxHeaderBytes = defaults.MaxHeaderBytes
	}
	if policy.ReadHeaderTimeout == 0 {
		policy.ReadHeaderTimeout = defaults.ReadHeaderTimeout
	}
	if policy.IdleTimeout == 0 {
		policy.IdleTimeout = defaults.IdleTimeout
	}
	if policy.ShutdownTimeout == 0 {
		policy.ShutdownTimeout = defaults.ShutdownTimeout
	}
	return policy
}
