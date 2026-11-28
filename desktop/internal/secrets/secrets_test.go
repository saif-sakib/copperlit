package secrets

import (
	"errors"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestLegacyCredentialsFollowRename(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	const username = "test-account"
	for _, account := range []string{githubKeyringAccount, "vjudge:" + username} {
		if err := keyring.Set(legacyKeyringService, account, "test-credential"); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := LoadGitHubToken(dir); err != nil || got != "test-credential" {
		t.Fatal("could not read existing GitHub token", err)
	}
	if got, err := LoadVjudgePassword(dir, username); err != nil || got != "test-credential" {
		t.Fatal("could not read existing Vjudge password", err)
	}
	for _, account := range []string{githubKeyringAccount, "vjudge:" + username} {
		if got, err := keyring.Get(keyringService, account); err != nil || got != "test-credential" {
			t.Fatal("credential missing from Copperlit keyring", err)
		}
	}
	DeleteGitHubToken(dir)
	DeleteVjudgePassword(dir, username)
	for _, service := range []string{keyringService, legacyKeyringService} {
		for _, account := range []string{githubKeyringAccount, "vjudge:" + username} {
			if _, err := keyring.Get(service, account); !errors.Is(err, keyring.ErrNotFound) {
				t.Fatal("disconnect left a saved credential", err)
			}
		}
	}
}
