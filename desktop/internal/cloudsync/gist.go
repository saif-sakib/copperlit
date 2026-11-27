package cloudsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultGitHubAPIBase = "https://api.github.com"

type GistClient struct {
	BaseURL    string
	HTTPClient *http.Client
}

func NewGistClient() *GistClient {
	return &GistClient{
		BaseURL: defaultGitHubAPIBase,
		HTTPClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

type gistFile struct {
	Filename  string `json:"filename,omitempty"`
	Content   string `json:"content"`
	Truncated bool   `json:"truncated,omitempty"`
	RawURL    string `json:"raw_url,omitempty"`
}

type gistPayload struct {
	ID          string              `json:"id,omitempty"`
	HTMLURL     string              `json:"html_url,omitempty"`
	Description string              `json:"description,omitempty"`
	Public      bool                `json:"public"`
	Files       map[string]gistFile `json:"files"`
}

type githubErrorBody struct {
	Message string `json:"message"`
}

func (c *GistClient) baseURL() string {
	b := strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if b == "" {
		return defaultGitHubAPIBase
	}
	return b
}

func (c *GistClient) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (c *GistClient) doReq(ctx context.Context, method, urlStr, token string, body any) ([]byte, int, error) {
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, urlStr, bodyReader)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "UpsolveTracker/1.0")
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return respBytes, resp.StatusCode, formatGitHubError(resp.StatusCode, respBytes)
	}
	return respBytes, resp.StatusCode, nil
}

func formatGitHubError(status int, body []byte) error {
	var ghErr githubErrorBody
	_ = json.Unmarshal(body, &ghErr)
	msg := strings.TrimSpace(ghErr.Message)
	switch status {
	case http.StatusUnauthorized:
		return errors.New("GitHub rejected token (401 Unauthorized) — check that the PAT is valid")
	case http.StatusForbidden:
		if msg != "" {
			return fmt.Errorf("GitHub access denied (403): %s — ensure the token has 'gist' permission", msg)
		}
		return errors.New("GitHub access denied (403) — ensure the token has 'gist' scope")
	case http.StatusNotFound:
		return errors.New("Gist not found (404) — check the Gist ID and confirm it belongs to this token")
	default:
		if msg != "" {
			return fmt.Errorf("GitHub API error (%d): %s", status, msg)
		}
		return fmt.Errorf("GitHub API returned HTTP %d", status)
	}
}

// ValidateToken verifies that the provided GitHub PAT can access the Gists API
// (works for both Classic PATs with `gist` scope and Fine-Grained PATs with `Gists: Read & Write`).
func (c *GistClient) ValidateToken(ctx context.Context, token string) error {
	if strings.TrimSpace(token) == "" {
		return errors.New("GitHub token is required")
	}
	_, _, err := c.doReq(ctx, http.MethodGet, c.baseURL()+"/gists?per_page=1", token, nil)
	return err
}

// FindExistingSyncGist scans the user's gists for SyncFilename (preferring private gists).
func (c *GistClient) FindExistingSyncGist(ctx context.Context, token string) (string, error) {
	raw, _, err := c.doReq(ctx, http.MethodGet, c.baseURL()+"/gists?per_page=100", token, nil)
	if err != nil {
		return "", err
	}
	var list []gistPayload
	if err := json.Unmarshal(raw, &list); err != nil {
		return "", fmt.Errorf("parse gists list: %w", err)
	}
	publicMatch := ""
	for _, g := range list {
		if _, ok := g.Files[SyncFilename]; ok && g.ID != "" {
			if !g.Public {
				return g.ID, nil
			}
			if publicMatch == "" {
				publicMatch = g.ID
			}
		}
	}
	return publicMatch, nil
}

// CreateSyncGist creates a new private gist holding SyncFilename.
func (c *GistClient) CreateSyncGist(ctx context.Context, token string, content []byte) (string, error) {
	reqBody := gistPayload{
		Description: "Upsolve Tracker Cloud Sync (Private)",
		Public:      false,
		Files: map[string]gistFile{
			SyncFilename: {Content: string(content)},
		},
	}
	raw, _, err := c.doReq(ctx, http.MethodPost, c.baseURL()+"/gists", token, reqBody)
	if err != nil {
		return "", err
	}
	var created gistPayload
	if err := json.Unmarshal(raw, &created); err != nil {
		return "", fmt.Errorf("parse created gist: %w", err)
	}
	if created.ID == "" {
		return "", errors.New("GitHub created gist without an ID")
	}
	return created.ID, nil
}

// FetchGist reads SyncFilename from the gist, following raw_url when truncated.
func (c *GistClient) FetchGist(ctx context.Context, token, gistID string) ([]byte, error) {
	gistID = strings.TrimSpace(gistID)
	if gistID == "" {
		return nil, errors.New("gist ID is required")
	}
	raw, _, err := c.doReq(ctx, http.MethodGet, c.baseURL()+"/gists/"+gistID, token, nil)
	if err != nil {
		return nil, err
	}
	var g gistPayload
	if err := json.Unmarshal(raw, &g); err != nil {
		return nil, fmt.Errorf("parse gist response: %w", err)
	}
	f, ok := g.Files[SyncFilename]
	if !ok {
		return nil, nil
	}
	if f.Truncated && strings.TrimSpace(f.RawURL) != "" {
		rawContent, _, err := c.doReq(ctx, http.MethodGet, f.RawURL, token, nil)
		if err != nil {
			return nil, fmt.Errorf("fetch truncated gist content: %w", err)
		}
		return rawContent, nil
	}
	return []byte(f.Content), nil
}

// UpdateGist writes SyncFilename content to an existing gist.
func (c *GistClient) UpdateGist(ctx context.Context, token, gistID string, content []byte) error {
	gistID = strings.TrimSpace(gistID)
	if gistID == "" {
		return errors.New("gist ID is required")
	}
	reqBody := map[string]any{
		"files": map[string]any{
			SyncFilename: map[string]string{
				"content": string(content),
			},
		},
	}
	_, _, err := c.doReq(ctx, http.MethodPatch, c.baseURL()+"/gists/"+gistID, token, reqBody)
	return err
}
