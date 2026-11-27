package httptransport

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/matbur/stargo/relay"
)

// ClientOption configures a Client.
type ClientOption func(*clientConfig)

type clientConfig struct {
	httpClient *http.Client
	reconnect  time.Duration
}

// WithHTTPClient sets the HTTP client. The default is an http.Client with no
// timeout, because a stream stays open for as long as the relay runs.
func WithHTTPClient(client *http.Client) ClientOption {
	return func(c *clientConfig) {
		if client != nil {
			c.httpClient = client
		}
	}
}

// WithReconnectDelay sets the wait between stream attempts. The default is
// 200 ms.
func WithReconnectDelay(delay time.Duration) ClientOption {
	return func(c *clientConfig) {
		if delay > 0 {
			c.reconnect = delay
		}
	}
}

// Client implements relay.Transport over a hub's HTTP endpoint.
type Client[T any] struct {
	baseURL    string
	httpClient *http.Client
	reconnect  time.Duration

	ctx    context.Context
	cancel context.CancelFunc
	once   sync.Once
}

// NewClient returns a client for the hub at baseURL, such as
// http://localhost:8080/relay. A trailing slash is ignored.
func NewClient[T any](baseURL string, opts ...ClientOption) *Client[T] {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		panic("httptransport: empty base URL")
	}
	config := clientConfig{
		httpClient: &http.Client{},
		reconnect:  200 * time.Millisecond,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&config)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Client[T]{
		baseURL:    baseURL,
		httpClient: config.httpClient,
		reconnect:  config.reconnect,
		ctx:        ctx,
		cancel:     cancel,
	}
}

// Publish sends event to the hub.
func (c *Client[T]) Publish(ctx context.Context, event relay.Event[T]) error {
	if c.ctx.Err() != nil {
		return relay.ErrTransportClosed
	}
	ctx, cancel := c.merge(ctx)
	defer cancel()

	payload, err := encode(event)
	if err != nil {
		return fmt.Errorf("httptransport: encode event: %w", err)
	}
	request, err := http.NewRequestWithContext(
		ctx, http.MethodPost, c.baseURL+publishPath, bytes.NewReader(payload),
	)
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")

	response, err := c.httpClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return fmt.Errorf("httptransport: publish: %s: %s", response.Status, strings.TrimSpace(string(message)))
	}
	_, _ = io.Copy(io.Discard, response.Body)
	return nil
}

// Receive streams events matching pattern from the hub and calls deliver for
// each one. It reconnects until ctx is cancelled or the client is closed.
func (c *Client[T]) Receive(ctx context.Context, pattern string, deliver func(relay.Event[T])) error {
	if !relay.ValidPattern(pattern) {
		return fmt.Errorf("httptransport: invalid pattern %q", pattern)
	}
	ctx, cancel := c.merge(ctx)
	defer cancel()

	for {
		_ = c.stream(ctx, pattern, deliver)
		if c.ctx.Err() != nil {
			return relay.ErrTransportClosed
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(c.reconnect):
		}
	}
}

// Close stops every stream and rejects later publications.
func (c *Client[T]) Close() error {
	c.once.Do(c.cancel)
	return nil
}

func (c *Client[T]) stream(ctx context.Context, pattern string, deliver func(relay.Event[T])) error {
	endpoint := c.baseURL + eventsPath + "?pattern=" + url.QueryEscape(pattern)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "text/event-stream")

	response, err := c.httpClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return fmt.Errorf("httptransport: subscribe: %s: %s", response.Status, strings.TrimSpace(string(message)))
	}

	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), maxEventSize)
	var data strings.Builder
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if data.Len() == 0 {
				continue
			}
			var event wireEvent[T]
			if err := json.Unmarshal([]byte(data.String()), &event); err != nil {
				return fmt.Errorf("httptransport: decode event: %w", err)
			}
			data.Reset()
			if relay.ValidSubject(event.Subject) {
				deliver(relay.Event[T]{
					Subject: event.Subject,
					Value:   event.Value,
					Origin:  event.Origin,
				})
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		value, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue
		}
		if data.Len() > 0 {
			data.WriteByte('\n')
		}
		data.WriteString(strings.TrimPrefix(value, " "))
	}
	return scanner.Err()
}

// merge ties ctx to the client lifetime, so Close aborts an in-flight request.
func (c *Client[T]) merge(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	merged, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(c.ctx, cancel)
	return merged, func() {
		stop()
		cancel()
	}
}
