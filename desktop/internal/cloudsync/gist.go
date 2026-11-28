package cloudsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultGitHubAPIBase = "https://api.github.com"

type GistClient struct {
	BaseURL      string
	HTTPClient   *http.Client
	OnServerTime func(serverTime time.Time, reqStart, reqEnd time.Time)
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
	respBytes, status, _, err := c.doReqWithHeaders(ctx, method, urlStr, token, body, nil)
	return respBytes, status, err
}

func (c *GistClient) doReqWithHeaders(
	ctx context.Context,
	method, urlStr, token string,
	body any,
	extraHeaders map[string]string,
) ([]byte, int, http.Header, error) {
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, 0, nil, err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, urlStr, bodyReader)
	if err != nil {
		return nil, 0, nil, err
	}
	if token = strings.TrimSpace(token); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "Copperlit/1.0")
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	for k, v := range extraHeaders {
		if strings.TrimSpace(v) != "" {
			req.Header.Set(k, v)
		}
	}

	reqStart := time.Now()
	resp, err := c.httpClient().Do(req)
	reqEnd := time.Now()
	if err != nil {
		return nil, 0, nil, err
	}
	defer resp.Body.Close()

	if c.OnServerTime != nil && resp.StatusCode >= 200 && resp.StatusCode < 400 {
		if hdrDate := strings.TrimSpace(resp.Header.Get("Date")); hdrDate != "" {
			if parsedDate, parseErr := http.ParseTime(hdrDate); parseErr == nil {
				c.OnServerTime(parsedDate.UTC(), reqStart, reqEnd)
			}
		}
	}

	if resp.StatusCode == http.StatusNotModified {
		return nil, resp.StatusCode, resp.Header, nil
	}

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return nil, resp.StatusCode, resp.Header, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return respBytes, resp.StatusCode, resp.Header, formatGitHubError(resp.StatusCode, respBytes)
	}
	return respBytes, resp.StatusCode, resp.Header, nil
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

// FindExistingSyncGist scans the user's gists for SyncFilename (secret gists only).
func (c *GistClient) FindExistingSyncGist(ctx context.Context, token string) (string, error) {
	raw, _, err := c.doReq(ctx, http.MethodGet, c.baseURL()+"/gists?per_page=100", token, nil)
	if err != nil {
		return "", err
	}
	var list []gistPayload
	if err := json.Unmarshal(raw, &list); err != nil {
		return "", fmt.Errorf("parse gists list: %w", err)
	}
	for _, g := range list {
		if _, ok := g.Files[SyncFilename]; ok && g.ID != "" && !g.Public {
			return g.ID, nil
		}
	}
	return "", nil
}

// CreateSyncGist creates a new secret gist holding SyncFilename.
func (c *GistClient) CreateSyncGist(ctx context.Context, token string, content []byte) (string, error) {
	reqBody := gistPayload{
		Description: "Copperlit Cloud Sync",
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

// FetchGistConditional reads SyncFilename from the gist using If-None-Match ETag when provided.
func (c *GistClient) FetchGistConditional(ctx context.Context, token, gistID, etag string) ([]byte, string, bool, error) {
	gistID = strings.TrimSpace(gistID)
	if gistID == "" {
		return nil, "", false, errors.New("gist ID is required")
	}
	var hdrs map[string]string
	if strings.TrimSpace(etag) != "" {
		hdrs = map[string]string{"If-None-Match": strings.TrimSpace(etag)}
	}
	raw, status, respHdr, err := c.doReqWithHeaders(ctx, http.MethodGet, c.baseURL()+"/gists/"+url.PathEscape(gistID), token, nil, hdrs)
	if status == http.StatusNotModified {
		return nil, etag, true, nil
	}
	if err != nil {
		return nil, "", false, err
	}
	newETag := strings.TrimSpace(respHdr.Get("ETag"))
	var g gistPayload
	if err := json.Unmarshal(raw, &g); err != nil {
		return nil, newETag, false, fmt.Errorf("parse gist response: %w", err)
	}
	if g.Public {
		return nil, newETag, false, errors.New("choose a secret GitHub Gist for sync")
	}
	f, ok := g.Files[SyncFilename]
	if !ok {
		return nil, newETag, false, nil
	}
	if f.Truncated {
		if strings.TrimSpace(f.RawURL) == "" {
			return nil, newETag, false, errors.New("GitHub did not provide the full Gist")
		}
		// Secret Gists can be read by URL. Only the GitHub API needs the token.
		rawContent, _, err := c.doReq(ctx, http.MethodGet, f.RawURL, "", nil)
		if err != nil {
			return nil, newETag, false, fmt.Errorf("fetch truncated gist content: %w", err)
		}
		return rawContent, newETag, false, nil
	}
	return []byte(f.Content), newETag, false, nil
}

// FetchGist reads SyncFilename from the gist, following raw_url when truncated.
func (c *GistClient) FetchGist(ctx context.Context, token, gistID string) ([]byte, error) {
	content, _, _, err := c.FetchGistConditional(ctx, token, gistID, "")
	return content, err
}

// UpdateGistWithETag writes SyncFilename content to an existing gist and returns the updated ETag.
func (c *GistClient) UpdateGistWithETag(ctx context.Context, token, gistID string, content []byte) (string, error) {
	gistID = strings.TrimSpace(gistID)
	if gistID == "" {
		return "", errors.New("gist ID is required")
	}
	reqBody := map[string]any{
		"files": map[string]any{
			SyncFilename: map[string]string{
				"content": string(content),
			},
		},
	}
	_, _, respHdr, err := c.doReqWithHeaders(ctx, http.MethodPatch, c.baseURL()+"/gists/"+url.PathEscape(gistID), token, reqBody, nil)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(respHdr.Get("ETag")), nil
}

// UpdateGist writes SyncFilename content to an existing gist.
func (c *GistClient) UpdateGist(ctx context.Context, token, gistID string, content []byte) error {
	_, err := c.UpdateGistWithETag(ctx, token, gistID, content)
	return err
}
