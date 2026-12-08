package calendar

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/redirect"
)

const fetchTimeout = 30 * time.Second
const maxBodyBytes = 10 << 20 // 10 MB

// FetchAuth holds optional credentials for a calendar feed.
// At most one of BearerToken or Username/Password is applied;
// BearerToken takes priority.
type FetchAuth struct {
	BearerToken string
	Username    string
	Password    string
}

// fetch_transport is nil, meaning Go's default. Tests substitute one that
// trusts their TLS server.
var fetch_transport http.RoundTripper

// Fetch downloads an .ics feed from url.
// It accepts webcal:// links and rejects HTML login pages.
// URL and any error details are never logged to avoid leaking credentials.
// auth may be nil when the feed requires no authentication.
func Fetch(ctx context.Context, rawURL string, auth *FetchAuth) ([]byte, error) {
	normalized := normalizeURL(rawURL)

	// A redirect must not carry the feed's credentials to another host, nor
	// step down from https to http (#208).
	has_auth := auth != nil && (auth.BearerToken != "" || auth.Username != "")
	c := &http.Client{Timeout: fetchTimeout, CheckRedirect: redirect.Check(has_auth)}
	c.Transport = fetch_transport

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, normalized, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", "youre-missing-a-meeting/1.0")
	if auth != nil {
		if auth.BearerToken != "" {
			req.Header.Set("Authorization", "Bearer "+auth.BearerToken)
		} else if auth.Username != "" {
			req.SetBasicAuth(auth.Username, auth.Password)
		}
	}

	resp, err := c.Do(req)
	if err != nil {
		// *url.Error embeds the full URL (which may carry a secret token),
		// so report only the underlying cause.
		var url_err *url.Error
		if errors.As(err, &url_err) {
			return nil, fmt.Errorf("fetch failed: %w", url_err.Err)
		}
		return nil, fmt.Errorf("fetch failed")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}

	if isHTMLPage(body) {
		return nil, fmt.Errorf("server returned an HTML page (probably a login redirect)")
	}

	return body, nil
}

// normalizeURL converts webcal:// to https://.
func normalizeURL(u string) string {
	u = strings.TrimSpace(u)
	if len(u) >= 9 && strings.EqualFold(u[:9], "webcal://") {
		return "https://" + u[9:]
	}
	if len(u) >= 10 && strings.EqualFold(u[:10], "webcals://") {
		return "https://" + u[10:]
	}
	return u
}

// isHTMLPage returns true when body starts with an HTML doctype or <html tag.
func isHTMLPage(body []byte) bool {
	trimmed := bytes.TrimSpace(body)
	lower := strings.ToLower(string(trimmed[:min(512, len(trimmed))]))
	return strings.HasPrefix(lower, "<!doctype html") ||
		strings.HasPrefix(lower, "<html")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
