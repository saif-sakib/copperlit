package secrets

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"
)

const keyringService = "upsolve-tracker"

type fallbackCred struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func fallbackPath(dataDir string) string {
	return filepath.Join(dataDir, "vj.cred")
}

func SaveVjudgePassword(dataDir, username, password string) error {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return errors.New("username and password required")
	}
	if err := keyring.Set(keyringService, "vjudge:"+username, password); err == nil {
		_ = os.Remove(fallbackPath(dataDir))
		return nil
	}
	// Fallback when no Secret Service daemon is running (e.g., headless or minimal DE)
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(fallbackCred{Username: username, Password: password})
	if err != nil {
		return err
	}
	return os.WriteFile(fallbackPath(dataDir), b, 0o600)
}

func LoadVjudgePassword(dataDir, username string) (string, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return "", errors.New("no vjudge username")
	}
	if pass, err := keyring.Get(keyringService, "vjudge:"+username); err == nil && pass != "" {
		return pass, nil
	}
	b, err := os.ReadFile(fallbackPath(dataDir))
	if err != nil {
		return "", err
	}
	var cred fallbackCred
	if err := json.Unmarshal(b, &cred); err != nil {
		return "", err
	}
	if cred.Username != username || cred.Password == "" {
		return "", errors.New("credentials mismatch")
	}
	return cred.Password, nil
}

func DeleteVjudgePassword(dataDir, username string) {
	if strings.TrimSpace(username) != "" {
		_ = keyring.Delete(keyringService, "vjudge:"+strings.TrimSpace(username))
	}
	_ = os.Remove(fallbackPath(dataDir))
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
	if tok, err := keyring.Get(keyringService, githubKeyringAccount); err == nil && strings.TrimSpace(tok) != "" {
		return strings.TrimSpace(tok), nil
	}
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
	return strings.TrimSpace(cred.Token), nil
}

// DeleteGitHubToken removes the GitHub PAT from both OS keyring and local fallback storage.
func DeleteGitHubToken(dataDir string) {
	_ = keyring.Delete(keyringService, githubKeyringAccount)
	_ = os.Remove(githubFallbackPath(dataDir))
}
