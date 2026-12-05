package webhook

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
)

// A transport failure must not put the webhook URL, which carries its token,
// into the returned error, or into the log line written from it (#189).
func TestSend_TransportFailureErrorHasNoURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	secret_url := srv.URL + "/services/T000/SECRETTOKEN?token=SECRETTOKEN"
	srv.Close() // every attempt is refused

	cfg := config.WebhookConfig{URL: secret_url, Format: "json"}
	err := Send(context.Background(), cfg, []byte(`{}`))
	if err == nil {
		t.Fatal("expected an error for a refused connection")
	}
	for _, leak := range []string{"SECRETTOKEN", "services/T000", "http://"} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("error %q leaks %q", err.Error(), leak)
		}
	}
	// A refused connection is transient, so the send must have been retried
	// to exhaustion rather than given up on the first attempt.
	if !strings.Contains(err.Error(), "exceeded 5 retries") {
		t.Errorf("error %q does not show the send was retried; transport errors must stay transient", err.Error())
	}
}

// An unparsable URL fails at once, and its error must not echo the URL.
func TestSend_UnparsableURLErrorHasNoURL(t *testing.T) {
	old := initRetryDelay
	initRetryDelay = time.Hour // an unparsable URL must not be retried
	t.Cleanup(func() { initRetryDelay = old })

	cfg := config.WebhookConfig{URL: "http://host.example/%zz/services/T000/SECRETTOKEN", Format: "json"}
	err := Send(context.Background(), cfg, []byte(`{}`))
	if err == nil {
		t.Fatal("expected an error for an unparsable URL")
	}
	if !strings.Contains(err.Error(), "build request") {
		t.Errorf("error %q does not mention the build request step", err.Error())
	}
	for _, leak := range []string{"SECRETTOKEN", "host.example", "http://"} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("error %q leaks %q", err.Error(), leak)
		}
	}
}

// The same holds for the ntfy adapter's own URL parsing.
func TestSend_NtfyUnparsableURLErrorHasNoURL(t *testing.T) {
	old := initRetryDelay
	initRetryDelay = time.Hour
	t.Cleanup(func() { initRetryDelay = old })

	cfg := config.WebhookConfig{URL: "http://host.example/%zz/topic", Format: config.FormatNtfy}
	err := Send(context.Background(), cfg, []byte(`{"message":"hi"}`))
	if err == nil {
		t.Fatal("expected an error for an unparsable ntfy URL")
	}
	if !strings.Contains(err.Error(), "ntfy URL") {
		t.Errorf("error %q does not mention the ntfy URL step", err.Error())
	}
	for _, leak := range []string{"host.example", "http://"} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("error %q leaks %q", err.Error(), leak)
		}
	}
}
