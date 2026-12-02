package webhook

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
)

const (
	maxRetries     = 5
	maxRetryDelay  = 30 * time.Second
	requestTimeout = 15 * time.Second
)

// initRetryDelay is the starting backoff for the retry loop.
// Tests set this to a very small value to avoid slow sleeps.
var initRetryDelay = time.Second

// Send posts payload to the webhook described by cfg.
// It retries on rate-limit (429) and server errors (5xx) with exponential
// backoff, and gives up immediately on shutdown or non-retryable errors.
func Send(ctx context.Context, cfg config.WebhookConfig, payload []byte) error {
	client := &http.Client{Timeout: requestTimeout}
	delay := initRetryDelay

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
			delay *= 2
			if delay > maxRetryDelay {
				delay = maxRetryDelay
			}
		}

		err := doSend(ctx, client, cfg, payload)
		if err == nil {
			return nil
		}

		var httpErr *httpError
		if !asHTTPError(err, &httpErr) {
			return err // non-HTTP error (network, etc.); retry
		}

		if httpErr.statusCode == http.StatusTooManyRequests {
			// Respect Retry-After if present.
			if ra := httpErr.retryAfter; ra > 0 {
				delay = ra
			}
			continue
		}
		if httpErr.statusCode >= 500 {
			continue
		}
		// 4xx (not 429): give up.
		return fmt.Errorf("webhook rejected: %d", httpErr.statusCode)
	}
	return fmt.Errorf("webhook: exceeded %d retries", maxRetries)
}

func doSend(ctx context.Context, client *http.Client, cfg config.WebhookConfig, payload []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.URL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range cfg.Headers {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}

	retryAfter := time.Duration(0)
	if ra := resp.Header.Get("Retry-After"); ra != "" {
		if secs, err2 := strconv.Atoi(ra); err2 == nil {
			retryAfter = time.Duration(secs) * time.Second
		}
	}

	return &httpError{statusCode: resp.StatusCode, retryAfter: retryAfter}
}

type httpError struct {
	statusCode int
	retryAfter time.Duration
}

func (e *httpError) Error() string {
	return fmt.Sprintf("HTTP %d", e.statusCode)
}

func asHTTPError(err error, out **httpError) bool {
	if e, ok := err.(*httpError); ok {
		*out = e
		return true
	}
	return false
}

// SendTest sends a test payload to verify the webhook configuration.
func SendTest(ctx context.Context, cfg config.WebhookConfig) error {
	payload := []byte(`{"test":true,"message":"Test from You're Missing a Meeting"}`)
	return Send(ctx, cfg, payload)
}
