package webhook

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
)

// redirect_target answers 200 and records what arrives at it.
type redirect_target struct {
	*httptest.Server
	hits    atomic.Int32
	headers atomic.Value // the http.Header of the last request
}

func new_redirect_target(t *testing.T) *redirect_target {
	t.Helper()
	tr := &redirect_target{}
	tr.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tr.hits.Add(1)
		tr.headers.Store(r.Header.Clone())
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(tr.Close)
	return tr
}

func (tr *redirect_target) saw(name string) string {
	h, _ := tr.headers.Load().(http.Header)
	if h == nil {
		return ""
	}
	return h.Get(name)
}

// redirector answers every request with a redirect to target.
func redirector(t *testing.T, target string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Custom headers are not forwarded to whatever a webhook redirects to
// (#208).
func TestSend_RedirectDoesNotCarryCustomHeadersToAnotherHost(t *testing.T) {
	dest := new_redirect_target(t)
	source := redirector(t, dest.URL)
	cfg := config.WebhookConfig{URL: source.URL, Format: config.FormatJSON,
		Headers: map[string]string{"X-Api-Key": "s3cret"}}

	err := Send(context.Background(), cfg, []byte(`{}`))
	if err == nil || !strings.Contains(err.Error(), "refused a redirect to another host") {
		t.Fatalf("err = %v, want the host change refused", err)
	}
	if dest.hits.Load() != 0 || dest.saw("X-Api-Key") != "" {
		t.Errorf("the other host received %d requests, X-Api-Key %q", dest.hits.Load(), dest.saw("X-Api-Key"))
	}
	if strings.Contains(err.Error(), dest.URL) {
		t.Errorf("the error names a URL: %v", err)
	}
}

// Without anything private on the request, a redirect is followed as
// before.
func TestSend_RedirectWithoutHeadersIsFollowed(t *testing.T) {
	dest := new_redirect_target(t)
	source := redirector(t, dest.URL)

	if err := Send(context.Background(), config.WebhookConfig{URL: source.URL, Format: config.FormatJSON}, []byte(`{}`)); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if dest.hits.Load() != 1 {
		t.Errorf("the redirected-to host received %d requests, want 1", dest.hits.Load())
	}
}

// A step down from https to http is refused (#208).
func TestSend_RedirectDoesNotStepDownToHTTP(t *testing.T) {
	dest := new_redirect_target(t)
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, dest.URL, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(secure.Close)
	old := webhook_transport
	webhook_transport = secure.Client().Transport
	t.Cleanup(func() { webhook_transport = old })

	err := Send(context.Background(), config.WebhookConfig{URL: secure.URL, Format: config.FormatJSON}, []byte(`{}`))
	if err == nil || !strings.Contains(err.Error(), "refused a redirect from https to http") {
		t.Fatalf("err = %v, want the downgrade refused", err)
	}
	if dest.hits.Load() != 0 {
		t.Errorf("the http host received %d requests", dest.hits.Load())
	}
}

// counting_listener counts the connections a server accepts.
type counting_listener struct {
	net.Listener
	accepted *int32
}

func (l *counting_listener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err == nil {
		atomic.AddInt32(l.accepted, 1)
	}
	return c, err
}

// A response body is drained, so the next send reuses the connection
// instead of opening another (#208).
func TestSend_ResponseBodyIsDrained(t *testing.T) {
	conns := new(int32)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	srv.Listener = &counting_listener{Listener: srv.Listener, accepted: conns}
	srv.Start()
	t.Cleanup(srv.Close)
	cfg := config.WebhookConfig{URL: srv.URL, Format: config.FormatJSON}

	for i := 0; i < 3; i++ {
		if err := Send(context.Background(), cfg, []byte(`{}`)); err != nil {
			t.Fatalf("send %d: %v", i, err)
		}
	}
	if got := atomic.LoadInt32(conns); got != 1 {
		t.Errorf("three sends opened %d connections; want 1, with the bodies drained", got)
	}
}
