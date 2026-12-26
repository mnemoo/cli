package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	conversationcore "github.com/mnemoo/cli/internal/conversations"
	"github.com/mnemoo/cli/internal/service"
	"github.com/mnemoo/cli/internal/stake"
	conversationui "github.com/mnemoo/cli/internal/tui/conversations"
	"github.com/mnemoo/cli/internal/upload"
)

func TestEnvironmentLoginUsesVerifiedAccountInBothModes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("Cookie") != "sid=verified" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/users":
			_, _ = io.WriteString(w, `{"id":"verified-user"}`)
		case "/teams":
			_, _ = io.WriteString(w, `[{"slug":"fixture"}]`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	t.Setenv("STAKE_KEYRING_DISABLE", "1")
	t.Setenv("STAKE_CONFIG_DIR", t.TempDir())
	t.Setenv("STAKE_API_URL", server.URL)
	t.Setenv("STAKE_SID", "invalid-secret")
	m := New()
	failed, _ := m.Update(doInit()())
	m = failed.(Model)
	if m.screen != screenInit || m.err == nil || !strings.Contains(m.viewInit(), "401") || strings.Contains(m.viewInit(), "invalid-secret") {
		t.Fatal("invalid environment session should show a redacted error")
	}
	retry, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil || retry.(Model).err != nil {
		t.Fatal("Enter should retry session validation")
	}
	t.Setenv("STAKE_SID", "verified")
	publish := NewPublish("math", ".", upload.ComplianceOptions{}, false)
	if publish.screen != screenInit {
		t.Fatal("publish must validate STAKE_SID before showing teams")
	}
	for _, model := range []Model{retry.(Model), publish} {
		t.Setenv("STAKE_SID", "verified")
		msg := doInit()()
		t.Setenv("STAKE_SID", "changed")
		next, _ := model.Update(msg)
		m = next.(Model)
		if m.user == nil || m.user.ID != "verified-user" || m.service == nil ||
			(m.mode == modeDefault && m.screen != screenMain) || (m.mode == modePublish && m.screen != screenTeams) {
			t.Fatalf("unexpected screen after login: %d", m.screen)
		}
		if teams, err := m.service.ListTeams(t.Context()); err != nil || len(teams) != 1 {
			t.Fatalf("subsequent requests did not use the verified session: %v", err)
		}
	}
	t.Setenv("STAKE_SID", "")
	if NewPublish("front", ".", upload.ComplianceOptions{}, false).screen != screenAccounts {
		t.Fatal("publish without STAKE_SID should retain the account selector")
	}
}

func TestGameConversationReturnsToExistingGameDetail(t *testing.T) {
	model := Model{
		screen: screenGameDetail, service: &service.Service{},
		conversationManager: &conversationcore.Manager{},
		selectedTeam:        &stake.Team{Slug: "team", Name: "Team"},
	}
	openedModel, _ := model.switchToGameConversation("team", "game", "Game")
	opened := openedModel.(Model)
	if opened.screen != screenConversations || opened.conversationReturn != screenGameDetail {
		t.Fatalf("unexpected direct thread route: screen=%d return=%d", opened.screen, opened.conversationReturn)
	}
	returnedModel, _ := opened.updateConversations(conversationui.GoBackMsg{})
	returned := returnedModel.(Model)
	if returned.screen != screenGameDetail {
		t.Fatalf("approval thread returned to screen %d, want game detail", returned.screen)
	}
}
