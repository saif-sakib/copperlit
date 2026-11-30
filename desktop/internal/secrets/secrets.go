package secrets

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"
)

const (
	keyringService       = "copperlit"
	legacyKeyringService = "upsolve-tracker"
)

func loadCredential(account string, fallback func() (string, error)) (string, error) {
	value, err := keyring.Get(keyringService, account)
	if err == nil && value != "" {
		return value, nil
	}
	value, fallbackErr := fallback()
	if fallbackErr == nil {
		return value, nil
	}
	if err == nil || errors.Is(err, keyring.ErrNotFound) {
		if value, err := keyring.Get(legacyKeyringService, account); err == nil && value != "" {
			_ = keyring.Set(keyringService, account, value)
			return value, nil
		}
	}
	return "", fallbackErr
}

func deleteCredential(account string) {
	if err := keyring.Delete(keyringService, account); err == nil || errors.Is(err, keyring.ErrNotFound) {
		_ = keyring.Delete(legacyKeyringService, account)
	}
}

const githubKeyringAccount = "github:gist_token"

type fallbackToken struct {
	Token string `json:"token"`
}

func githubFallbackPath(dataDir string) string {
	return filepath.Join(dataDir, "gh.cred")
}

// SaveGitHubToken stores the GitHub PAT in the OS keyring or a 0600 fallback file.
func SaveGitHubToken(dataDir, token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return errors.New("github token required")
	}
	if err := keyring.Set(keyringService, githubKeyringAccount, token); err == nil {
		_ = os.Remove(githubFallbackPath(dataDir))
		return nil
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(fallbackToken{Token: token})
	if err != nil {
		return err
	}
	return os.WriteFile(githubFallbackPath(dataDir), b, 0o600)
}

// LoadGitHubToken retrieves the GitHub PAT from the OS keyring or local fallback file.
func LoadGitHubToken(dataDir string) (string, error) {
	token, err := loadCredential(githubKeyringAccount, func() (string, error) {
		b, err := os.ReadFile(githubFallbackPath(dataDir))
		if err != nil {
			return "", err
		}
		var cred fallbackToken
		if err := json.Unmarshal(b, &cred); err != nil {
			return "", err
		}
		if strings.TrimSpace(cred.Token) == "" {
			return "", errors.New("empty github token")
		}
		return cred.Token, nil
	})
	return strings.TrimSpace(token), err
}

// DeleteGitHubToken removes the GitHub PAT from both OS keyring and local fallback storage.
func DeleteGitHubToken(dataDir string) {
	deleteCredential(githubKeyringAccount)
	_ = os.Remove(githubFallbackPath(dataDir))
}
