package calendar

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// redirect_target serves a feed and records the requests that reach it.
type redirect_target struct {
	*httptest.Server
	hits atomic.Int32
	auth atomic.Value // the Authorization header of the last request, or ""
}

func new_redirect_target(t *testing.T) *redirect_target {
	t.Helper()
	tr := &redirect_target{}
	tr.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tr.hits.Add(1)
		tr.auth.Store(r.Header.Get("Authorization"))
		_, _ = w.Write([]byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nEND:VCALENDAR\r\n"))
	}))
	t.Cleanup(tr.Close)
	return tr
}

func (tr *redirect_target) authorization() string {
	a, _ := tr.auth.Load().(string)
	return a
}

// redirector answers every request with a redirect to target.
func redirector(t *testing.T, target string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target, http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func feed_auth(token string) *FetchAuth { return &FetchAuth{BearerToken: token} }

// A feed's credentials are not carried to whatever host the feed redirects
// to (#208).
func TestFetch_RedirectDoesNotCarryCredentialsToAnotherHost(t *testing.T) {
	dest := new_redirect_target(t)
	source := redirector(t, dest.URL)

	_, err := Fetch(context.Background(), source.URL, feed_auth("s3cret"))
	if err == nil || !strings.Contains(err.Error(), "refused a redirect to another host") {
		t.Fatalf("err = %v, want the host change refused", err)
	}
	if dest.hits.Load() != 0 || strings.Contains(dest.authorization(), "s3cret") {
		t.Errorf("the other host received %d requests, Authorization %q", dest.hits.Load(), dest.authorization())
	}
	if strings.Contains(err.Error(), dest.URL) || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("the error names a URL or the token: %v", err)
	}
}

// A feed that needs no credentials can still redirect, as public feeds do.
func TestFetch_RedirectWithoutCredentialsIsFollowed(t *testing.T) {
	dest := new_redirect_target(t)
	source := redirector(t, dest.URL)

	body, err := Fetch(context.Background(), source.URL, nil)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if dest.hits.Load() != 1 || !strings.Contains(string(body), "BEGIN:VCALENDAR") {
		t.Errorf("%d requests at the destination, body %q; want 1 and the feed", dest.hits.Load(), body)
	}
	if dest.authorization() != "" {
		t.Errorf("a request without credentials sent Authorization %q", dest.authorization())
	}
}

// A step down from https to http is refused, credentials or not (#208).
func TestFetch_RedirectDoesNotStepDownToHTTP(t *testing.T) {
	dest := new_redirect_target(t)
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, dest.URL, http.StatusFound)
	}))
	t.Cleanup(secure.Close)
	old := fetch_transport
	fetch_transport = secure.Client().Transport
	t.Cleanup(func() { fetch_transport = old })

	_, err := Fetch(context.Background(), secure.URL, feed_auth("s3cret"))
	if err == nil || !strings.Contains(err.Error(), "refused a redirect from https to http") {
		t.Fatalf("err = %v, want the downgrade refused", err)
	}
	if dest.hits.Load() != 0 {
		t.Errorf("the http host received %d requests", dest.hits.Load())
	}
}
