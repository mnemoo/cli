package accounts

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/mnemoo/cli/internal/auth"
)

func TestPublishChecksActiveAccountBeforeSelecting(t *testing.T) {
	t.Setenv("STAKE_CONFIG_DIR", t.TempDir())
	t.Setenv("STAKE_KEYRING_DISABLE", "1")
	t.Setenv("STAKE_SID", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/users" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		switch r.Header.Get("Cookie") {
		case "sid=fresh":
			_, _ = io.WriteString(w, `{"id":"active","name":"Verified"}`)
		case "sid=stale":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			t.Error("selected the wrong profile")
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer server.Close()
	t.Setenv("STAKE_API_URL", server.URL+"/api")
	cfg := &auth.AccountsConfig{Active: "active", Accounts: []auth.Account{{ID: "first"}, {ID: "active", Name: "Cached"}}}
	if err := auth.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = auth.DeleteSID("active") })
	selectActive := func(sid string) tea.Msg {
		t.Helper()
		if err := auth.SetSID("active", sid); err != nil {
			t.Fatal(err)
		}
		m := NewSelector()
		m, _ = m.Update(m.loadAccounts()())
		if m.cursor != 1 {
			t.Fatal("account selector did not start on the active profile")
		}
		_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		for _, action := range cmd().(tea.BatchMsg) {
			switch msg := action().(type) {
			case SwitchedMsg, NeedLoginMsg, switchErrorMsg:
				return msg
			}
		}
		t.Fatal("no session check")
		return nil
	}
	if _, ok := selectActive("stale").(NeedLoginMsg); !ok {
		t.Fatal("publish accepted stale account details")
	}
	if msg, ok := selectActive("fresh").(SwitchedMsg); !ok || msg.Session == nil || msg.Session.Name != "Verified" {
		t.Fatal("publish did not use the verified profile")
	}
}
