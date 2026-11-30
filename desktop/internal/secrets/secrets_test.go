package secrets

import (
	"errors"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestLegacyCredentialsFollowRename(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	if err := keyring.Set(legacyKeyringService, githubKeyringAccount, "test-credential"); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadGitHubToken(dir); err != nil || got != "test-credential" {
		t.Fatal("could not read existing GitHub token", err)
	}
	if got, err := keyring.Get(keyringService, githubKeyringAccount); err != nil || got != "test-credential" {
		t.Fatal("credential missing from Copperlit keyring", err)
	}
	DeleteGitHubToken(dir)
	for _, service := range []string{keyringService, legacyKeyringService} {
		if _, err := keyring.Get(service, githubKeyringAccount); !errors.Is(err, keyring.ErrNotFound) {
			t.Fatal("disconnect left a saved credential", err)
		}
	}
}
