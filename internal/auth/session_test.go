package auth

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testStudio(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	t.Setenv("STAKE_KEYRING_DISABLE", "1")
	t.Setenv("STAKE_SID", "")
	t.Setenv("STAKE_CONFIG_DIR", t.TempDir())
	oldStore := memStore
	memStore = map[string]string{}
	t.Cleanup(func() { memStore = oldStore })

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.RequestURI() != "/api/users" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected Studio request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	t.Setenv("STAKE_API_URL", server.URL+"/api/")
}

func TestEnvironmentSessionOverridesSavedAccountWithoutChangingIt(t *testing.T) {
	testStudio(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Cookie") {
		case "sid=saved-token":
			_, _ = io.WriteString(w, `{"id":"saved","name":"Saved"}`)
		case "sid=env-token==":
			_, _ = io.WriteString(w, `{"id":"temp","name":"Temporary"}`)
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	})
	if _, err := Login("saved-token"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STAKE_SID", " sid=env-token==\n")
	s, login, err := Init()
	if err != nil || login || s == nil || s.ID != "temp" {
		t.Fatalf("environment session: login=%t err=%v", login, err)
	}
	t.Setenv("STAKE_SID", "invalid-secret")
	if s, login, err := Init(); s != nil || login || !errors.Is(err, ErrSessionExpired) ||
		!strings.Contains(err.Error(), "STAKE_SID") || strings.Contains(err.Error(), "invalid-secret") {
		t.Fatal("invalid environment session should identify STAKE_SID without revealing its value")
	}
	t.Setenv("STAKE_SID", "")
	if user, err := s.Client.GetCurrentUser(t.Context()); err != nil || user.ID != "temp" {
		t.Fatalf("client lost its verified identity: %v", err)
	}
	if sid, err := GetActiveSID(); err != nil || sid != "saved-token" || len(memStore) != 1 {
		t.Fatal("environment session modified the keyring or active profile")
	}
	data, err := os.ReadFile(filepath.Join(os.Getenv("STAKE_CONFIG_DIR"), "accounts.json"))
	if err != nil || strings.Contains(string(data), "token") || strings.Contains(string(data), "temp") {
		t.Fatalf("accounts.json leaked session data or environment profile: %v", err)
	}
}

func TestSavedSessionLoginAndRecovery(t *testing.T) {
	testStudio(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Cookie") {
		case "sid=current":
			_, _ = io.WriteString(w, `{"id":"alice"}`)
		case "sid=other":
			_, _ = io.WriteString(w, `{"id":"bob"}`)
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	})
	if err := SaveConfig(&AccountsConfig{Active: "alice", Accounts: []Account{{ID: "alice"}}}); err != nil {
		t.Fatal(err)
	}
	for _, sid := range []string{"", "old"} {
		if sid != "" {
			if err := SetSID("alice", sid); err != nil {
				t.Fatal(err)
			}
		}
		if s, login, err := Init(); s != nil || !login || err != nil {
			t.Fatalf("missing or expired session: login=%t err=%v", login, err)
		}
	}
	if _, err := Login("current"); err != nil {
		t.Fatal(err)
	}
	if _, err := Login("old"); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("unexpected error: %v", err)
	}
	if s, login, err := Init(); err != nil || login || s == nil || s.ID != "alice" {
		t.Fatalf("failed login replaced good session: login=%t err=%v", login, err)
	}
	if _, err := Login("other"); err != nil {
		t.Fatal(err)
	}
	if err := SetSID("alice", "other"); err != nil {
		t.Fatal(err)
	}
	if _, err := SwitchAccount("alice"); !NeedsLogin(err) {
		t.Fatal("accepted a different account's session")
	}
	if cfg, err := LoadConfig(); err != nil || cfg.Active != "bob" {
		t.Fatal("failed switch changed the active profile")
	}
}

func TestOnlyExpiredSessionReturnsToLogin(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"permission", 403, "private", "403"},
		{"rate limit", 429, "private", "429"},
		{"outage", 503, "private", "503"},
		{"malformed", 200, "<html>private</html>", "decoding"},
		{"missing user", 200, `{"id":""}`, "user ID"},
		{"wrong origin", 307, "private", "redirect"},
		{"sign in", 303, "private", ""},
		{"unauthorized", 401, "private", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testStudio(t, func(w http.ResponseWriter, r *http.Request) {
				switch tc.status {
				case 303:
					w.Header().Set("Location", "/auth/login?redirect=/dashboard")
				case 307:
					w.Header().Set("Location", "https://studio.invalid/signin")
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			})
			if err := SaveConfig(&AccountsConfig{Active: "a", Accounts: []Account{{ID: "a"}}}); err != nil {
				t.Fatal(err)
			}
			if err := SetSID("a", "saved-session"); err != nil {
				t.Fatal(err)
			}
			s, login, err := Init()
			if s != nil || login != (tc.want == "") || (err == nil) != login {
				t.Fatalf("login=%t err=%v", login, err)
			}
			if err != nil && (!strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private")) {
				t.Fatalf("bad diagnostic: %v", err)
			}
			if sid, err := GetActiveSID(); err != nil || sid != "saved-session" {
				t.Fatal("error discarded saved session")
			}
		})
	}
}
