package codeforces

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const defaultBaseURL = "https://codeforces.com"

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func NewClient() *Client {
	return &Client{
		BaseURL: defaultBaseURL,
		HTTP:    &http.Client{Timeout: 30 * time.Second},
	}
}

type Contest struct {
	ID               int    `json:"id"`
	Name             string `json:"name"`
	Type             string `json:"type"`
	Phase            string `json:"phase"`
	DurationSeconds  int64  `json:"durationSeconds"`
	StartTimeSeconds int64  `json:"startTimeSeconds"`
}

type Problem struct {
	ContestID int      `json:"contestId"`
	Index     string   `json:"index"`
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Rating    int      `json:"rating"`
	Tags      []string `json:"tags"`
}

type ProblemsetResult struct {
	Problems []Problem `json:"problems"`
}

type Submission struct {
	ID                  int64   `json:"id"`
	ContestID           int     `json:"contestId"`
	CreationTimeSeconds int64   `json:"creationTimeSeconds"`
	Problem             Problem `json:"problem"`
	Verdict             string  `json:"verdict"`
}

type apiEnvelope struct {
	Status  string          `json:"status"`
	Comment string          `json:"comment"`
	Result  json.RawMessage `json:"result"`
}

func (c *Client) getJSON(path string, target any) error {
	var lastErr = "unknown error"
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(1200*attempt) * time.Millisecond)
		}
		req, err := http.NewRequest(http.MethodGet, strings.TrimRight(c.BaseURL, "/")+path, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "UpsolveTracker/1.0")

		resp, err := c.HTTP.Do(req)
		if err != nil {
			lastErr = "network: " + err.Error()
			continue
		}
		body, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = "read body: " + readErr.Error()
			continue
		}

		var env apiEnvelope
		if err := json.Unmarshal(body, &env); err == nil && resp.StatusCode == http.StatusOK && env.Status == "OK" {
			if err := json.Unmarshal(env.Result, target); err != nil {
				return fmt.Errorf("decode Codeforces result: %w", err)
			}
			return nil
		}

		if env.Comment != "" {
			lastErr = env.Comment
		} else {
			lastErr = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}

		lower := strings.ToLower(lastErr)
		if !strings.Contains(lower, "limit exceeded") &&
			!strings.HasPrefix(lower, "http 5") &&
			!strings.Contains(lower, "temporarily") {
			break
		}
	}
	return fmt.Errorf("Codeforces API: %s", lastErr)
}

func (c *Client) GetContests() ([]Contest, error) {
	var out []Contest
	if err := c.getJSON("/api/contest.list", &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) GetProblemset() ([]Problem, error) {
	var out ProblemsetResult
	if err := c.getJSON("/api/problemset.problems", &out); err != nil {
		return nil, err
	}
	return out.Problems, nil
}

func (c *Client) GetUserSubmissions(handle string) ([]Submission, error) {
	const pageSize = 5000
	all := make([]Submission, 0)
	for from := 1; from <= 100000; from += pageSize {
		path := fmt.Sprintf("/api/user.status?handle=%s&from=%d&count=%d",
			url.QueryEscape(handle), from, pageSize)
		var batch []Submission
		if err := c.getJSON(path, &batch); err != nil {
			return nil, err
		}
		all = append(all, batch...)
		if len(batch) < pageSize {
			break
		}
		time.Sleep(400 * time.Millisecond)
	}
	return all, nil
}

// ContestMatches checks exclude list first (exclude beats include).
func ContestMatches(name string, include, exclude []string) bool {
	for _, ex := range exclude {
		if ex != "" && strings.Contains(name, ex) {
			return false
		}
	}
	for _, inc := range include {
		if inc != "" && strings.Contains(name, inc) {
			return true
		}
	}
	return false
}

var (
	cfContestURLRe    = regexp.MustCompile(`(?i)codeforces\.com/(?:contest|gym)/(\d+)/problem/([A-Z0-9]+)`)
	cfProblemsetURLRe = regexp.MustCompile(`(?i)codeforces\.com/problemset/problem/(\d+)/([A-Z0-9]+)`)
	cfShortRe         = regexp.MustCompile(`(?i)^(\d+)\s*[#/\-\s]*([A-Z][0-9]*)$`)
)

func ParseProblemInput(raw string) (int, string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, "", false
	}
	if m := cfContestURLRe.FindStringSubmatch(s); len(m) == 3 {
		cid, err := strconv.Atoi(m[1])
		if err == nil && cid > 0 {
			return cid, strings.ToUpper(m[2]), true
		}
	}
	if m := cfProblemsetURLRe.FindStringSubmatch(s); len(m) == 3 {
		cid, err := strconv.Atoi(m[1])
		if err == nil && cid > 0 {
			return cid, strings.ToUpper(m[2]), true
		}
	}
	if m := cfShortRe.FindStringSubmatch(s); len(m) == 3 {
		cid, err := strconv.Atoi(m[1])
		if err == nil && cid > 0 {
			return cid, strings.ToUpper(m[2]), true
		}
	}
	return 0, "", false
}
