package updater

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsNewer_SameVersion(t *testing.T) {
	if IsNewer("v1.2.3", "1.2.3") {
		t.Error("same version should not be newer")
	}
}

func TestIsNewer_NewerVersion(t *testing.T) {
	if !IsNewer("v1.2.4", "1.2.3") {
		t.Error("v1.2.4 should be newer than 1.2.3")
	}
}

func TestIsNewer_EmptyLatest(t *testing.T) {
	if IsNewer("", "1.0.0") {
		t.Error("empty latest should not be newer")
	}
}

func TestIsNewer_DevBuild(t *testing.T) {
	if IsNewer("v1.2.3", "dev") {
		t.Error("dev build should never trigger update")
	}
}

func TestIsNewer_EmptyCurrent(t *testing.T) {
	if IsNewer("v1.2.3", "") {
		t.Error("empty current should not trigger update")
	}
}

func TestLatestTag_OK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := json.Marshal(map[string]string{"tag_name": "v1.0.0"})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	orig := releasesAPI
	releasesAPI = srv.URL
	defer func() { releasesAPI = orig }()

	got, err := LatestTag()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "v1.0.0" {
		t.Errorf("want v1.0.0, got %q", got)
	}
}

func TestLatestTag_NonOKStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	_, err := latestTagFromURL(srv.URL)
	if err == nil {
		t.Error("expected error for 404 response")
	}
}

func TestLatestTag_InvalidJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json"))
	}))
	defer srv.Close()

	_, err := latestTagFromURL(srv.URL)
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestLatestTag_NetworkError(t *testing.T) {
	_, err := latestTagFromURL("http://127.0.0.1:1")
	if err == nil {
		t.Error("expected error for unreachable server")
	}
}
