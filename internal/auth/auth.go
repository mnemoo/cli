package auth

import (
	"errors"
	"fmt"
	"os"

	"github.com/zalando/go-keyring"

	"github.com/mnemoo/cli/internal/api"
)

func HasEnvSID() bool {
	return os.Getenv("STAKE_SID") != ""
}

func NeedsLogin(err error) bool {
	return errors.Is(err, keyring.ErrNotFound) || errors.Is(err, ErrSessionExpired) ||
		errors.Is(err, api.ErrInvalidSID) || errors.Is(err, errAccountMismatch)
}

func Init() (*Session, bool, error) {
	if sid := os.Getenv("STAKE_SID"); sid != "" {
		session, err := ValidateSession(sid)
		if err != nil {
			return nil, false, fmt.Errorf("STAKE_SID: %w (unset STAKE_SID to use saved accounts)", err)
		}
		return session, false, nil
	}

	cfg, err := LoadConfig()
	if err != nil {
		return nil, false, fmt.Errorf("loading config: %w", err)
	}

	active := cfg.ActiveAccount()
	if active == nil {
		return nil, true, nil
	}

	session, err := savedSession(active.ID)
	if NeedsLogin(err) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}

	cfg.UpsertAccount(session.User)
	_ = SaveConfig(cfg)

	return session, false, nil
}

func Login(sid string) (*Session, error) {
	session, err := ValidateSession(sid)
	if err != nil {
		return nil, fmt.Errorf("validating session: %w", err)
	}

	cfg, err := LoadConfig()
	if err != nil {
		return nil, fmt.Errorf("loading config: %w", err)
	}

	if err := SetSID(session.ID, sid); err != nil {
		return nil, fmt.Errorf("saving to keyring: %w", err)
	}
	cfg.UpsertAccount(session.User)
	cfg.Active = session.ID

	if err := SaveConfig(cfg); err != nil {
		return nil, fmt.Errorf("saving config: %w", err)
	}

	return session, nil
}

func Logout(accountID string) error {
	_ = DeleteSID(accountID)

	cfg, err := LoadConfig()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	cfg.RemoveAccount(accountID)

	if err := SaveConfig(cfg); err != nil {
		return fmt.Errorf("saving config: %w", err)
	}

	return nil
}

func SwitchAccount(accountID string) (*Session, error) {
	cfg, err := LoadConfig()
	if err != nil {
		return nil, fmt.Errorf("loading config: %w", err)
	}

	acc := cfg.FindAccount(accountID)
	if acc == nil {
		return nil, ErrAccountNotFound
	}

	session, err := savedSession(accountID)
	if err != nil {
		return nil, fmt.Errorf("validating session: %w", err)
	}

	cfg.UpsertAccount(session.User)
	cfg.Active = session.ID

	if err := SaveConfig(cfg); err != nil {
		return nil, fmt.Errorf("saving config: %w", err)
	}

	return session, nil
}

func ListAccounts() ([]Account, string, error) {
	cfg, err := LoadConfig()
	if err != nil {
		return nil, "", fmt.Errorf("loading config: %w", err)
	}
	return cfg.Accounts, cfg.Active, nil
}
