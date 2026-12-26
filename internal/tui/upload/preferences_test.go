package upload

import (
	"path/filepath"
	"testing"

	"github.com/mnemoo/cli/internal/testutil"
)

func TestUploadPreferencesDefaultToPublish(t *testing.T) {
	t.Setenv("STAKE_CONFIG_DIR", t.TempDir())
	preferences, path, err := loadUploadPreferences()
	if err != nil {
		t.Fatalf("load defaults: %v", err)
	}
	if !preferences.PublishAfterUpload || preferences.ChangeApprovalVersion {
		t.Fatalf("unexpected defaults: %#v", preferences)
	}
	if filepath.Base(path) != "upload-preferences.json" {
		t.Fatalf("unexpected path: %s", path)
	}
}

func TestUploadPreferencesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("STAKE_CONFIG_DIR", dir)
	path, err := saveUploadPreferences(uploadPreferences{
		PublishAfterUpload:    false,
		ChangeApprovalVersion: true,
	})
	if err != nil {
		t.Fatalf("save preferences: %v", err)
	}
	testutil.RequireMode(t, path, 0o600)
	loaded, _, err := loadUploadPreferences()
	if err != nil {
		t.Fatalf("reload preferences: %v", err)
	}
	if !loaded.PublishAfterUpload || !loaded.ChangeApprovalVersion {
		t.Fatalf("dependency normalization was not preserved: %#v", loaded)
	}
}
