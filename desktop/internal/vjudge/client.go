package vjudge

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const defaultBaseURL = "https://vjudge.net"

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func NewClient() *Client {
	return &Client{
		BaseURL: defaultBaseURL,
		HTTP: &http.Client{
			Timeout: 25 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *Client) Login(username, password string) (string, error) {
	form := url.Values{}
	form.Set("username", username)
	form.Set("password", password)

	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/user/login", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "UpsolveTracker/1.0")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("vjudge network: %w", err)
	}
	bodyBytes, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	body := strings.TrimSpace(string(bodyBytes))

	if resp.StatusCode != http.StatusOK || !strings.EqualFold(body, "success") {
		if body != "" && len(body) < 120 {
			return "", fmt.Errorf("Vjudge said: %s", body)
		}
		return "", fmt.Errorf("Vjudge rejected the login (HTTP %d)", resp.StatusCode)
	}

	cookies := resp.Cookies()
	jar := make([]string, 0, len(cookies))
	for _, ck := range cookies {
		if ck.Name != "" {
			jar = append(jar, ck.Name+"="+ck.Value)
		}
	}
	if len(jar) == 0 {
		for _, raw := range resp.Header.Values("Set-Cookie") {
			part := strings.Split(raw, ";")[0]
			if strings.Contains(part, "=") {
				jar = append(jar, part)
			}
		}
	}
	if len(jar) == 0 {
		return "", errors.New("Vjudge returned no session cookie")
	}
	return strings.Join(jar, "; "), nil
}

type statusRow struct {
	OJ      string `json:"oj"`
	ProbNum string `json:"probNum"`
	Status  string `json:"status"`
}

type statusResp struct {
	Data            []statusRow `json:"data"`
	RecordsFiltered int         `json:"recordsFiltered"`
}

var cfProbNumRe = regexp.MustCompile(`^(\d+)([A-Z][0-9]?)$`)

func (c *Client) FetchAttempts(username, password string) (solved map[string]bool, tried map[string]bool, complete bool, err error) {
	cookie, err := c.Login(username, password)
	if err != nil {
		return nil, nil, false, err
	}
	solved = make(map[string]bool)
	tried = make(map[string]bool)
	const pageSize = 500

	for page := 0; page < 6; page++ {
		u := fmt.Sprintf("%s/status/data?draw=1&start=%d&length=%d&un=%s&OJId=All&probNum=&res=0&language=&orderBy=run_id",
			strings.TrimRight(c.BaseURL, "/"), page*pageSize, pageSize, url.QueryEscape(username))
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			return nil, nil, false, err
		}
		req.Header.Set("Cookie", cookie)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "UpsolveTracker/1.0")

		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, nil, false, fmt.Errorf("vjudge status: %w", err)
		}
		body, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, nil, false, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		if readErr != nil {
			return nil, nil, false, readErr
		}

		var parsed statusResp
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, nil, false, errors.New("unexpected Vjudge response")
		}
		if parsed.Data == nil {
			return nil, nil, false, errors.New("Vjudge returned no submission history")
		}
		for _, r := range parsed.Data {
			if !strings.EqualFold(r.OJ, "codeforces") {
				continue
			}
			m := cfProbNumRe.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(r.ProbNum)))
			if len(m) != 3 {
				continue
			}
			key := m[1] + "#" + m[2]
			tried[key] = true
			if strings.EqualFold(strings.TrimSpace(r.Status), "accepted") {
				solved[key] = true
			}
		}
		if len(parsed.Data) == 0 ||
			(parsed.RecordsFiltered > 0 && page*pageSize+len(parsed.Data) >= parsed.RecordsFiltered) ||
			(parsed.RecordsFiltered == 0 && len(parsed.Data) < pageSize) {
			return solved, tried, true, nil
		}
		if len(parsed.Data) < pageSize {
			// The server capped the requested page and reported more history.
			break
		}
		if page < 5 {
			time.Sleep(300 * time.Millisecond)
		}
	}
	return solved, tried, false, nil
}
