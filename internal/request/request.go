// Package request carries the request body policy between the server and the
// body readers that need the effective limit.
package request

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

var (
	// ErrTooLarge is returned when a body read exceeds the configured limit.
	ErrTooLarge = errors.New("request: body too large")
	// ErrTimeout is returned when a body read exceeds the configured timeout.
	ErrTimeout = errors.New("request: body timeout")
)

type maxBodyKey struct{}

// WithMaxBody returns a context carrying the effective body limit.
func WithMaxBody(ctx context.Context, max int64) context.Context {
	if max <= 0 {
		return ctx
	}
	return context.WithValue(ctx, maxBodyKey{}, max)
}

// MaxBody returns the body limit stored in ctx, if any.
func MaxBody(ctx context.Context) (int64, bool) {
	if ctx == nil {
		return 0, false
	}
	max, ok := ctx.Value(maxBodyKey{}).(int64)
	return max, ok && max > 0
}

// Limit wraps body so it returns ErrTooLarge past max bytes and ErrTimeout when
// timeout expires before the body is read. A zero max disables the size limit,
// and a zero timeout disables the timeout.
func Limit(body io.ReadCloser, max int64, timeout time.Duration) io.ReadCloser {
	if body == nil || (max <= 0 && timeout <= 0) {
		return body
	}
	limited := &limitedBody{body: body, hasMax: max > 0, remaining: max}
	if timeout > 0 {
		limited.timer = time.AfterFunc(timeout, func() {
			limited.timedOut.Store(true)
			_ = limited.body.Close()
		})
	}
	return limited
}

type limitedBody struct {
	body      io.ReadCloser
	hasMax    bool
	remaining int64
	timedOut  atomic.Bool
	timer     *time.Timer
	closeOnce sync.Once
}

func (b *limitedBody) Read(p []byte) (int, error) {
	if b.timedOut.Load() {
		return 0, ErrTimeout
	}
	allowed := int64(-1)
	if b.hasMax {
		if b.remaining < 0 {
			return 0, ErrTooLarge
		}
		allowed = b.remaining
		// Read one byte past the limit so an oversized body is detected
		// without buffering it whole.
		if int64(len(p)) > allowed+1 {
			p = p[:allowed+1]
		}
	}

	n, err := b.body.Read(p)

	if b.hasMax {
		if int64(n) > allowed {
			b.remaining = -1
			return int(allowed), ErrTooLarge
		}
		b.remaining -= int64(n)
	}
	if err != nil {
		if b.timedOut.Load() || isTimeout(err) {
			b.timedOut.Store(true)
			return n, ErrTimeout
		}
		return n, err
	}
	return n, nil
}

func (b *limitedBody) Close() error {
	b.closeOnce.Do(func() {
		if b.timer != nil {
			b.timer.Stop()
		}
	})
	return b.body.Close()
}

func isTimeout(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}
