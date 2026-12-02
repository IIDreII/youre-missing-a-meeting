package webhook

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
)

func init() {
	// Use a very short retry delay so retry tests complete quickly.
	initRetryDelay = time.Millisecond
}

func TestSend_RetriesOn5xx_ThenSucceeds(t *testing.T) {
	var call_count int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&call_count, 1)
		if n < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	wh := config.WebhookConfig{URL: srv.URL, Format: config.FormatJSON}
	err := Send(context.Background(), wh, []byte(`{}`))
	if err != nil {
		t.Errorf("expected success after retries, got: %v", err)
	}
	if call_count < 3 {
		t.Errorf("expected at least 3 calls, got %d", call_count)
	}
}

func TestSend_RetriesOn429_ThenSucceeds(t *testing.T) {
	var call_count int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&call_count, 1)
		if n == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	wh := config.WebhookConfig{URL: srv.URL, Format: config.FormatJSON}
	err := Send(context.Background(), wh, []byte(`{}`))
	if err != nil {
		t.Errorf("expected success after 429 retry, got: %v", err)
	}
	if call_count < 2 {
		t.Errorf("expected at least 2 calls, got %d", call_count)
	}
}

func TestSend_GivesUpOn4xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()

	wh := config.WebhookConfig{URL: srv.URL, Format: config.FormatJSON}
	err := Send(context.Background(), wh, []byte(`{}`))
	if err == nil {
		t.Error("expected error for 400 response")
	}
}

func TestSend_ExceedsMaxRetries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	wh := config.WebhookConfig{URL: srv.URL, Format: config.FormatJSON}
	err := Send(context.Background(), wh, []byte(`{}`))
	if err == nil {
		t.Error("expected error after max retries exhausted")
	}
}

func TestSend_ContextCancelledDuringRetryWait(t *testing.T) {
	var call_count int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&call_count, 1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	// Cancel the context immediately so it's cancelled before the retry wait.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	wh := config.WebhookConfig{URL: srv.URL, Format: config.FormatJSON}
	err := Send(ctx, wh, []byte(`{}`))
	if err == nil {
		t.Error("expected error when context is cancelled")
	}
}

func TestSend_NetworkError_ReturnsImmediately(t *testing.T) {
	wh := config.WebhookConfig{URL: "http://127.0.0.1:1", Format: config.FormatJSON}
	err := Send(context.Background(), wh, []byte(`{}`))
	if err == nil {
		t.Error("expected error for unreachable server")
	}
}
