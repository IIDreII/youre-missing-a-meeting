package webhook

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/calendar"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
)

func apprise_payload() Payload {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := calendar.Meeting{Summary: "Standup", Start: now.Add(5 * time.Minute), JoinURL: "https://meet.example/abc"}
	return Payload{Reminder: calendar.Reminder{Meeting: m, MinutesBefore: 5}, Now: now}
}

func TestFormatApprise(t *testing.T) {
	body, err := Format(config.FormatApprise, apprise_payload())
	if err != nil {
		t.Fatal(err)
	}
	var msg apprise_message
	if err := json.Unmarshal(body, &msg); err != nil {
		t.Fatal(err)
	}
	if msg.Title == "" || !strings.Contains(msg.Body, "Standup") || !strings.Contains(msg.Body, "https://meet.example/abc") {
		t.Fatalf("unexpected message %+v", msg)
	}
}

func TestSendAppriseRejectsBadURLWithoutLeakingIt(t *testing.T) {
	cfg := config.WebhookConfig{URL: "nosuchscheme://secret_token", Format: config.FormatApprise}
	body, _ := Format(config.FormatApprise, apprise_payload())
	err := Send(context.Background(), cfg, body)
	if err == nil {
		t.Fatal("want error for unsupported scheme")
	}
	if strings.Contains(err.Error(), "secret_token") {
		t.Fatalf("error leaks the URL: %v", err)
	}
}

func TestSendAppriseDelivers(t *testing.T) {
	var got string
	srv := httptest_server(t, &got)
	defer srv.Close()
	cfg := config.WebhookConfig{URL: "json://" + strings.TrimPrefix(srv.URL, "http://"), Format: config.FormatApprise}
	body, _ := Format(config.FormatApprise, apprise_payload())
	if err := Send(context.Background(), cfg, body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "Standup") {
		t.Fatalf("service did not receive the reminder: %q", got)
	}
}

func httptest_server(t *testing.T, got *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*got = string(b)
		w.WriteHeader(http.StatusOK)
	}))
}
