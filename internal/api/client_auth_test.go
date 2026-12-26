package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStudioSessionEndpoint(t *testing.T) {
	for _, raw := range []string{"", "https://studio.engine.io/api/", "https://stake-engine.com/api/"} {
		t.Setenv("STAKE_API_URL", raw)
		if got := getBaseURL(); got != "https://studio.engine.io/api" {
			t.Fatalf("base URL for %q = %q", raw, got)
		}
	}
	t.Setenv("STAKE_API_URL", "https://example.invalid/custom/api/")
	if getBaseURL() != "https://example.invalid/custom/api" {
		t.Fatal("lost custom API URL")
	}
}

func TestSessionInputAndTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "sid=demo" {
			t.Error("sent malformed credential to server")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		<-r.Context().Done()
	}))
	defer server.Close()
	t.Setenv("STAKE_API_URL", server.URL)
	for _, sid := range []string{"", "sid=", "sid=secret; another=secret", "secret\r\nsecret", "secret secret"} {
		if _, err := NewClient(sid).GetCurrentUser(t.Context()); !errors.Is(err, ErrInvalidSID) || strings.Contains(err.Error(), "secret") {
			t.Fatal("malformed SID was accepted or included in the error")
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := NewClient("demo").GetCurrentUser(ctx); !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrSessionExpired) {
		t.Fatalf("timeout incorrectly classified: %v", err)
	}
}
