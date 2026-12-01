package cloudsync

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/secrets"
)

const (
	DriveSyncFilename   = "copperlit-sync.json"
	GoogleDriveScope    = "https://www.googleapis.com/auth/drive.appdata"
	defaultGoogleAuth   = "https://accounts.google.com/o/oauth2/v2/auth"
	defaultGoogleToken  = "https://oauth2.googleapis.com/token"
	defaultDriveAPIBase = "https://www.googleapis.com/drive/v3"
	defaultDriveUpload  = "https://www.googleapis.com/upload/drive/v3"
)

// Release builds may inject a shared Google Desktop OAuth client via -ldflags -X.
var (
	DefaultGoogleClientID     = ""
	DefaultGoogleClientSecret = ""
)

// HasBuiltinGoogleAuth reports whether this build includes a shared Google OAuth client ID.
func HasBuiltinGoogleAuth() bool {
	return strings.TrimSpace(DefaultGoogleClientID) != ""
}

// ResolveGoogleCredentials selects input > saved > build-time default credentials without
// pairing a newly entered client ID with a stale saved client secret.
func ResolveGoogleCredentials(inputID, inputSecret, savedID, savedSecret string) (string, string) {
	id := strings.TrimSpace(inputID)
	secret := strings.TrimSpace(inputSecret)
	sID := strings.TrimSpace(savedID)
	sSecret := strings.TrimSpace(savedSecret)

	switch {
	case id != "":
		if secret == "" && id == sID {
			secret = sSecret
		}
		return id, secret
	case sID != "":
		if secret == "" {
			secret = sSecret
		}
		return sID, secret
	default:
		bID := strings.TrimSpace(DefaultGoogleClientID)
		bSecret := strings.TrimSpace(DefaultGoogleClientSecret)
		if bID != "" && secret == "" {
			secret = bSecret
		}
		return bID, secret
	}
}

type googleAPIError struct {
	StatusCode int
	Message    string
}

func (e *googleAPIError) Error() string {
	return e.Message
}

func isGoogleStatus(err error, status int) bool {
	var apiErr *googleAPIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == status
}

type GoogleDriveClient struct {
	AuthURL       string
	TokenURL      string
	APIBaseURL    string
	UploadBaseURL string
	HTTPClient    *http.Client
	OnServerTime  func(serverTime time.Time, reqStart, reqEnd time.Time)
}

func NewGoogleDriveClient() *GoogleDriveClient {
	return &GoogleDriveClient{
		AuthURL:       defaultGoogleAuth,
		TokenURL:      defaultGoogleToken,
		APIBaseURL:    defaultDriveAPIBase,
		UploadBaseURL: defaultDriveUpload,
		HTTPClient: &http.Client{
			Timeout: 20 * time.Second,
		},
	}
}

func (c *GoogleDriveClient) authURL() string {
	if b := strings.TrimRight(strings.TrimSpace(c.AuthURL), "/"); b != "" {
		return b
	}
	return defaultGoogleAuth
}

func (c *GoogleDriveClient) tokenURL() string {
	if b := strings.TrimRight(strings.TrimSpace(c.TokenURL), "/"); b != "" {
		return b
	}
	return defaultGoogleToken
}

func (c *GoogleDriveClient) apiBase() string {
	if b := strings.TrimRight(strings.TrimSpace(c.APIBaseURL), "/"); b != "" {
		return b
	}
	return defaultDriveAPIBase
}

func (c *GoogleDriveClient) uploadBase() string {
	if b := strings.TrimRight(strings.TrimSpace(c.UploadBaseURL), "/"); b != "" {
		return b
	}
	return defaultDriveUpload
}

func (c *GoogleDriveClient) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 20 * time.Second}
}

type oauthTokenResponse struct {
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	ExpiresIn        int    `json:"expires_in"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

type driveErrorEnvelope struct {
	Error            json.RawMessage `json:"error"`
	ErrorDescription string          `json:"error_description"`
}

type driveFileMeta struct {
	ID           string `json:"id"`
	Name         string `json:"name,omitempty"`
	ModifiedTime string `json:"modifiedTime,omitempty"`
	MD5Checksum  string `json:"md5Checksum,omitempty"`
	Trashed      bool   `json:"trashed,omitempty"`
}

type driveFilesList struct {
	Files []driveFileMeta `json:"files"`
}

type driveAboutResp struct {
	User struct {
		EmailAddress string `json:"emailAddress"`
		DisplayName  string `json:"displayName"`
	} `json:"user"`
}

// AuthorizeLoopback opens the system browser to Google OAuth 2.0 + PKCE and captures
// the authorization code on an ephemeral 127.0.0.1 loopback server.
func (c *GoogleDriveClient) AuthorizeLoopback(
	ctx context.Context,
	clientID, clientSecret string,
	openBrowser func(string),
) (secrets.GoogleDriveToken, error) {
	clientID = strings.TrimSpace(clientID)
	clientSecret = strings.TrimSpace(clientSecret)
	if clientID == "" {
		return secrets.GoogleDriveToken{}, errors.New("Google OAuth Client ID is required")
	}
	if openBrowser == nil {
		return secrets.GoogleDriveToken{}, errors.New("cannot open browser for Google sign-in")
	}

	var verifierRaw [32]byte
	if _, err := rand.Read(verifierRaw[:]); err != nil {
		return secrets.GoogleDriveToken{}, err
	}
	verifier := base64.RawURLEncoding.EncodeToString(verifierRaw[:])
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	var stateRaw [16]byte
	if _, err := rand.Read(stateRaw[:]); err != nil {
		return secrets.GoogleDriveToken{}, err
	}
	state := hex.EncodeToString(stateRaw[:])

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return secrets.GoogleDriveToken{}, fmt.Errorf("start local callback listener: %w", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	redirectURI := fmt.Sprintf("http://127.0.0.1:%d/callback", port)

	type cbResult struct {
		code string
		err  error
	}
	resCh := make(chan cbResult, 1)

	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if errParam := strings.TrimSpace(q.Get("error")); errParam != "" {
			msg := "Google sign-in was cancelled or denied (" + errParam + ")."
			writeOAuthCallbackHTML(w, http.StatusOK, false, msg)
			select {
			case resCh <- cbResult{err: errors.New(msg)}:
			default:
			}
			return
		}
		gotState := strings.TrimSpace(q.Get("state"))
		if subtle.ConstantTimeCompare([]byte(gotState), []byte(state)) != 1 {
			msg := "OAuth state mismatch. Please retry signing in."
			writeOAuthCallbackHTML(w, http.StatusBadRequest, false, msg)
			select {
			case resCh <- cbResult{err: errors.New(msg)}:
			default:
			}
			return
		}
		code := strings.TrimSpace(q.Get("code"))
		if code == "" {
			msg := "Missing authorization code from Google."
			writeOAuthCallbackHTML(w, http.StatusBadRequest, false, msg)
			select {
			case resCh <- cbResult{err: errors.New(msg)}:
			default:
			}
			return
		}
		writeOAuthCallbackHTML(w, http.StatusOK, true, "You can close this browser tab and return to Copperlit.")
		select {
		case resCh <- cbResult{code: code}:
		default:
		}
	})

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		_ = srv.Serve(ln)
	}()
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(shutCtx)
		cancel()
		_ = srv.Close()
	}()

	params := url.Values{}
	params.Set("client_id", clientID)
	params.Set("redirect_uri", redirectURI)
	params.Set("response_type", "code")
	params.Set("scope", GoogleDriveScope)
	params.Set("code_challenge", challenge)
	params.Set("code_challenge_method", "S256")
	params.Set("state", state)
	params.Set("access_type", "offline")
	params.Set("prompt", "select_account consent")
	openBrowser(c.authURL() + "?" + params.Encode())

	waitCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()

	var code string
	select {
	case r := <-resCh:
		if r.err != nil {
			return secrets.GoogleDriveToken{}, r.err
		}
		code = r.code
	case <-waitCtx.Done():
		if errors.Is(waitCtx.Err(), context.DeadlineExceeded) {
			return secrets.GoogleDriveToken{}, errors.New("Google sign-in timed out — please try again")
		}
		return secrets.GoogleDriveToken{}, errors.New("Google sign-in cancelled")
	}

	tok, err := c.exchangeCode(ctx, clientID, clientSecret, code, redirectURI, verifier)
	if err != nil {
		return secrets.GoogleDriveToken{}, err
	}
	if email, eErr := c.FetchAccountEmail(ctx, tok.AccessToken); eErr == nil && email != "" {
		tok.Email = email
	}
	return tok, nil
}

func writeOAuthCallbackHTML(w http.ResponseWriter, status int, ok bool, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	title := "Copperlit Sync Connected"
	accent := "#22c55e"
	if !ok {
		title = "Copperlit Sign-In Issue"
		accent = "#ef4444"
	}
	_, _ = fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><title>%s</title><style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#0c1018;color:#eef2f7;font-family:system-ui,-apple-system,sans-serif}.card{max-width:420px;padding:24px 28px;border-radius:14px;background:#131924;border:1px solid %s;text-align:center}h2{margin:0 0 8px;font-size:19px}p{margin:0;color:#9aa7b8;font-size:14px;line-height:1.5}</style></head><body><div class="card"><h2>%s</h2><p>%s</p></div></body></html>`,
		html.EscapeString(title), accent, html.EscapeString(title), html.EscapeString(message))
}

func (c *GoogleDriveClient) exchangeCode(
	ctx context.Context,
	clientID, clientSecret, code, redirectURI, verifier string,
) (secrets.GoogleDriveToken, error) {
	form := url.Values{}
	form.Set("client_id", clientID)
	if clientSecret != "" {
		form.Set("client_secret", clientSecret)
	}
	form.Set("code", code)
	form.Set("code_verifier", verifier)
	form.Set("grant_type", "authorization_code")
	form.Set("redirect_uri", redirectURI)
	return c.postTokenForm(ctx, form, "")
}

// RefreshToken exchanges a Google OAuth refresh token for a fresh access token.
func (c *GoogleDriveClient) RefreshToken(
	ctx context.Context,
	clientID, clientSecret, refreshToken string,
) (secrets.GoogleDriveToken, error) {
	clientID = strings.TrimSpace(clientID)
	refreshToken = strings.TrimSpace(refreshToken)
	if clientID == "" || refreshToken == "" {
		return secrets.GoogleDriveToken{}, errors.New("Google Drive credentials missing — please sign in again")
	}
	form := url.Values{}
	form.Set("client_id", clientID)
	if strings.TrimSpace(clientSecret) != "" {
		form.Set("client_secret", strings.TrimSpace(clientSecret))
	}
	form.Set("refresh_token", refreshToken)
	form.Set("grant_type", "refresh_token")
	return c.postTokenForm(ctx, form, refreshToken)
}

func (c *GoogleDriveClient) postTokenForm(
	ctx context.Context,
	form url.Values,
	fallbackRefresh string,
) (secrets.GoogleDriveToken, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL(), strings.NewReader(form.Encode()))
	if err != nil {
		return secrets.GoogleDriveToken{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Copperlit/1.0")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return secrets.GoogleDriveToken{}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return secrets.GoogleDriveToken{}, err
	}
	var tr oauthTokenResponse
	_ = json.Unmarshal(body, &tr)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || strings.TrimSpace(tr.AccessToken) == "" {
		msg := strings.TrimSpace(tr.ErrorDescription)
		if msg == "" {
			msg = strings.TrimSpace(tr.Error)
		}
		if msg == "" {
			msg = fmt.Sprintf("Google token error (HTTP %d)", resp.StatusCode)
		}
		return secrets.GoogleDriveToken{}, &googleAPIError{StatusCode: resp.StatusCode, Message: msg}
	}
	refresh := strings.TrimSpace(tr.RefreshToken)
	if refresh == "" {
		refresh = strings.TrimSpace(fallbackRefresh)
	}
	expiresIn := tr.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	expiry := time.Now().UTC().Add(time.Duration(expiresIn) * time.Second).Format(time.RFC3339)
	return secrets.GoogleDriveToken{
		AccessToken:  strings.TrimSpace(tr.AccessToken),
		RefreshToken: refresh,
		Expiry:       expiry,
	}, nil
}

func (c *GoogleDriveClient) doDriveReq(
	ctx context.Context,
	method, urlStr, accessToken string,
	contentType string,
	body []byte,
) ([]byte, int, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, urlStr, reader)
	if err != nil {
		return nil, 0, err
	}
	if strings.TrimSpace(accessToken) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(accessToken))
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Copperlit/1.0")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	reqStart := time.Now()
	resp, err := c.httpClient().Do(req)
	reqEnd := time.Now()
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	if c.OnServerTime != nil && resp.StatusCode >= 200 && resp.StatusCode < 400 {
		if hdrDate := strings.TrimSpace(resp.Header.Get("Date")); hdrDate != "" {
			if parsedDate, parseErr := http.ParseTime(hdrDate); parseErr == nil {
				c.OnServerTime(parsedDate.UTC(), reqStart, reqEnd)
			}
		}
	}

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return respBytes, resp.StatusCode, formatGoogleError(resp.StatusCode, respBytes)
	}
	return respBytes, resp.StatusCode, nil
}

func formatGoogleError(status int, body []byte) error {
	var env driveErrorEnvelope
	_ = json.Unmarshal(body, &env)
	var apiErr struct {
		Message string `json:"message"`
	}
	var oauthCode string
	if len(env.Error) > 0 {
		if err := json.Unmarshal(env.Error, &apiErr); err != nil {
			_ = json.Unmarshal(env.Error, &oauthCode)
		}
	}
	msg := strings.TrimSpace(apiErr.Message)
	if msg == "" {
		msg = strings.TrimSpace(env.ErrorDescription)
	}
	if msg == "" {
		msg = strings.TrimSpace(oauthCode)
	}
	switch status {
	case http.StatusUnauthorized:
		return &googleAPIError{StatusCode: status, Message: "Google Drive session expired (401) — reconnect Google Drive"}
	case http.StatusForbidden:
		if msg != "" {
			return &googleAPIError{StatusCode: status, Message: fmt.Sprintf("Google Drive access denied (403): %s", msg)}
		}
		return &googleAPIError{StatusCode: status, Message: "Google Drive access denied (403)"}
	case http.StatusNotFound:
		return &googleAPIError{StatusCode: status, Message: "Google Drive sync file not found (404)"}
	default:
		if msg != "" {
			return &googleAPIError{StatusCode: status, Message: fmt.Sprintf("Google Drive API error (%d): %s", status, msg)}
		}
		return &googleAPIError{StatusCode: status, Message: fmt.Sprintf("Google Drive API returned HTTP %d", status)}
	}
}

// FetchAccountEmail retrieves the signed-in Google account email for display.
func (c *GoogleDriveClient) FetchAccountEmail(ctx context.Context, accessToken string) (string, error) {
	u := c.apiBase() + "/about?fields=" + url.QueryEscape("user(emailAddress,displayName)")
	raw, _, err := c.doDriveReq(ctx, http.MethodGet, u, accessToken, "", nil)
	if err != nil {
		return "", err
	}
	var about driveAboutResp
	if err := json.Unmarshal(raw, &about); err != nil {
		return "", err
	}
	return strings.TrimSpace(about.User.EmailAddress), nil
}

// FindSyncFile locates DriveSyncFilename inside the user's private Google Drive appDataFolder.
func (c *GoogleDriveClient) FindSyncFile(ctx context.Context, accessToken string) (fileID, md5Checksum string, err error) {
	q := fmt.Sprintf("name = '%s' and trashed = false", DriveSyncFilename)
	u := c.apiBase() + "/files?spaces=appDataFolder&q=" + url.QueryEscape(q) +
		"&fields=" + url.QueryEscape("files(id,name,modifiedTime,md5Checksum)") +
		"&orderBy=" + url.QueryEscape("modifiedTime desc") + "&pageSize=5"
	raw, _, err := c.doDriveReq(ctx, http.MethodGet, u, accessToken, "", nil)
	if err != nil {
		return "", "", err
	}
	var list driveFilesList
	if err := json.Unmarshal(raw, &list); err != nil {
		return "", "", fmt.Errorf("parse Google Drive file list: %w", err)
	}
	if len(list.Files) == 0 {
		return "", "", nil
	}
	return strings.TrimSpace(list.Files[0].ID), strings.TrimSpace(list.Files[0].MD5Checksum), nil
}

// CreateSyncFile creates DriveSyncFilename in appDataFolder using a multipart/related upload.
func (c *GoogleDriveClient) CreateSyncFile(ctx context.Context, accessToken string, content []byte) (fileID, md5Checksum string, err error) {
	var bRnd [8]byte
	_, _ = rand.Read(bRnd[:])
	boundary := "copperlit_" + hex.EncodeToString(bRnd[:])

	metaBytes, err := json.Marshal(map[string]any{
		"name":    DriveSyncFilename,
		"parents": []string{"appDataFolder"},
	})
	if err != nil {
		return "", "", err
	}

	var buf bytes.Buffer
	buf.WriteString("--" + boundary + "\r\n")
	buf.WriteString("Content-Type: application/json; charset=UTF-8\r\n\r\n")
	buf.Write(metaBytes)
	buf.WriteString("\r\n--" + boundary + "\r\n")
	buf.WriteString("Content-Type: application/json; charset=UTF-8\r\n\r\n")
	buf.Write(content)
	buf.WriteString("\r\n--" + boundary + "--\r\n")

	u := c.uploadBase() + "/files?uploadType=multipart&fields=" + url.QueryEscape("id,modifiedTime,md5Checksum")
	raw, _, err := c.doDriveReq(ctx, http.MethodPost, u, accessToken, "multipart/related; boundary="+boundary, buf.Bytes())
	if err != nil {
		return "", "", err
	}
	var created driveFileMeta
	if err := json.Unmarshal(raw, &created); err != nil {
		return "", "", fmt.Errorf("parse created Google Drive file: %w", err)
	}
	if strings.TrimSpace(created.ID) == "" {
		return "", "", errors.New("Google Drive created file without an ID")
	}
	return strings.TrimSpace(created.ID), strings.TrimSpace(created.MD5Checksum), nil
}

// FetchFileConditional checks md5Checksum metadata and downloads content only when changed.
func (c *GoogleDriveClient) FetchFileConditional(
	ctx context.Context,
	accessToken, fileID, knownChecksum string,
) (content []byte, newChecksum string, notModified bool, err error) {
	fileID = strings.TrimSpace(fileID)
	if fileID == "" {
		return nil, "", false, errors.New("Google Drive file ID is required")
	}
	metaURL := c.apiBase() + "/files/" + url.PathEscape(fileID) + "?fields=" + url.QueryEscape("id,md5Checksum,trashed")
	rawMeta, _, err := c.doDriveReq(ctx, http.MethodGet, metaURL, accessToken, "", nil)
	if err != nil {
		return nil, "", false, err
	}
	var meta driveFileMeta
	if err := json.Unmarshal(rawMeta, &meta); err != nil {
		return nil, "", false, fmt.Errorf("parse Google Drive file metadata: %w", err)
	}
	if meta.Trashed {
		return nil, "", false, &googleAPIError{StatusCode: http.StatusNotFound, Message: "Google Drive sync file was trashed (404)"}
	}
	newChecksum = strings.TrimSpace(meta.MD5Checksum)
	if strings.TrimSpace(knownChecksum) != "" && newChecksum == strings.TrimSpace(knownChecksum) {
		return nil, newChecksum, true, nil
	}

	mediaURL := c.apiBase() + "/files/" + url.PathEscape(fileID) + "?alt=media"
	rawContent, _, err := c.doDriveReq(ctx, http.MethodGet, mediaURL, accessToken, "", nil)
	if err != nil {
		return nil, newChecksum, false, err
	}
	return rawContent, newChecksum, false, nil
}

// UpdateFile overwrites the existing Drive sync JSON file and returns the updated MD5 checksum.
func (c *GoogleDriveClient) UpdateFile(ctx context.Context, accessToken, fileID string, content []byte) (string, error) {
	fileID = strings.TrimSpace(fileID)
	if fileID == "" {
		return "", errors.New("Google Drive file ID is required")
	}
	u := c.uploadBase() + "/files/" + url.PathEscape(fileID) + "?uploadType=media&fields=" + url.QueryEscape("id,modifiedTime,md5Checksum")
	raw, _, err := c.doDriveReq(ctx, http.MethodPatch, u, accessToken, "application/json; charset=UTF-8", content)
	if err != nil {
		return "", err
	}
	var updated driveFileMeta
	if err := json.Unmarshal(raw, &updated); err != nil {
		return "", fmt.Errorf("parse updated Google Drive file: %w", err)
	}
	return strings.TrimSpace(updated.MD5Checksum), nil
}
