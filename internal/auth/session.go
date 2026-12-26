package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/mnemoo/cli/internal/api"
	"github.com/mnemoo/cli/internal/stake"
)

var ErrSessionExpired = api.ErrSessionExpired
var errAccountMismatch = errors.New("saved session belongs to a different account, sign in again")

type User = stake.User

// Session keeps the verified identity and its client together. A subsequent
// keyring or environment lookup could select a different account.
type Session struct {
	*User
	Client *api.Client
}

func ValidateSession(sid string) (*Session, error) {
	client := api.NewClient(sid)
	user, err := client.GetCurrentUser(context.Background())
	if err != nil {
		return nil, err
	}
	return &Session{User: user, Client: client}, nil
}

func savedSession(accountID string) (*Session, error) {
	sid, err := GetSID(accountID)
	if err != nil {
		return nil, fmt.Errorf("reading keyring: %w", err)
	}
	session, err := ValidateSession(sid)
	if err != nil {
		return nil, err
	}
	if session.ID != accountID {
		return nil, errAccountMismatch
	}
	return session, nil
}
