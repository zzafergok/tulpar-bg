// Package httpclient provides an OTel-instrumented outbound HTTP client with timeouts.
package httpclient

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// Client wraps stdlib http.Client with explicit timeouts, OTel tracing, and pooled transport.
type Client struct {
	inner *http.Client
}

// New constructs an outbound HTTP client with bounded timeouts and OTel instrumentation.
func New(timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	baseTransport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
	}
	return &Client{
		inner: &http.Client{
			Timeout:   timeout,
			Transport: otelhttp.NewTransport(baseTransport),
		},
	}
}

// Do executes req bound to ctx and returns the response (caller must close Body).
func (c *Client) Do(ctx context.Context, req *http.Request) (*http.Response, error) {
	resp, err := c.inner.Do(req.WithContext(ctx)) //nolint:gosec // generic outbound HTTP client executes caller-constructed request
	if err != nil {
		return nil, fmt.Errorf("http client request failed: %w", err)
	}
	return resp, nil
}
