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
	"sync"
	"time"
)

const defaultBaseURL = "https://codeforces.com"

type Client struct {
	BaseURL string
	HTTP    *http.Client

	requestMu   sync.Mutex
	nextRequest time.Time
	interval    time.Duration

	catalogMu     sync.Mutex
	contests      []Contest
	contestsUntil time.Time
	problems      []Problem
	problemsUntil time.Time
}

func NewClient() *Client {
	return &Client{
		BaseURL:  defaultBaseURL,
		HTTP:     &http.Client{Timeout: 20 * time.Second},
		interval: 2 * time.Second,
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

func (c *Client) waitForRequest() {
	if c.interval <= 0 {
		return
	}
	c.requestMu.Lock()
	defer c.requestMu.Unlock()
	if wait := time.Until(c.nextRequest); wait > 0 {
		time.Sleep(wait)
	}
	c.nextRequest = time.Now().Add(c.interval)
}

func getJSON[T any](c *Client, path string, target *T) error {
	lastErr := "unknown response"
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequest(http.MethodGet, strings.TrimRight(c.BaseURL, "/")+path, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "UpsolveTracker/1.0")
		c.waitForRequest()
		resp, err := c.HTTP.Do(req)
		if err != nil {
			lastErr = "network: " + err.Error()
			continue
		}

		var env struct {
			Status  string `json:"status"`
			Comment string `json:"comment"`
			Result  T      `json:"result"`
		}
		decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&env)
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK && env.Status == "OK" {
			if decodeErr != nil {
				return fmt.Errorf("decode Codeforces response: %w", decodeErr)
			}
			*target = env.Result
			return nil
		}

		lastErr = env.Comment
		if lastErr == "" {
			lastErr = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		lower := strings.ToLower(lastErr)
		if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 &&
			!strings.Contains(lower, "limit exceeded") && !strings.Contains(lower, "temporarily") {
			break
		}
	}
	return fmt.Errorf("Codeforces API: %s", lastErr)
}

// GetContests returns the latest short-lived contest catalog. Callers treat it as read-only.
func (c *Client) GetContests() ([]Contest, error) {
	c.catalogMu.Lock()
	defer c.catalogMu.Unlock()
	if time.Now().Before(c.contestsUntil) {
		return c.contests, nil
	}
	var contests []Contest
	if err := getJSON(c, "/api/contest.list", &contests); err != nil {
		return nil, err
	}
	if contests == nil {
		return nil, fmt.Errorf("Codeforces returned no contest catalog")
	}
	c.contests, c.contestsUntil = contests, time.Now().Add(5*time.Minute)
	return contests, nil
}

// GetProblemset returns the latest short-lived problem catalog. Callers treat it as read-only.
func (c *Client) GetProblemset() ([]Problem, error) {
	c.catalogMu.Lock()
	defer c.catalogMu.Unlock()
	if time.Now().Before(c.problemsUntil) {
		return c.problems, nil
	}
	var result ProblemsetResult
	if err := getJSON(c, "/api/problemset.problems", &result); err != nil {
		return nil, err
	}
	if result.Problems == nil {
		return nil, fmt.Errorf("Codeforces returned no problem catalog")
	}
	c.problems, c.problemsUntil = result.Problems, time.Now().Add(5*time.Minute)
	return result.Problems, nil
}

// VisitUserSubmissions processes one page at a time. Complete is false when
// the page limit is reached and absence of a verdict cannot be verified.
func (c *Client) VisitUserSubmissions(handle string, visit func(Submission)) (complete bool, err error) {
	const pageSize = 5000
	for from := 1; from <= 100000; from += pageSize {
		path := fmt.Sprintf("/api/user.status?handle=%s&from=%d&count=%d", url.QueryEscape(handle), from, pageSize)
		var page []Submission
		if err := getJSON(c, path, &page); err != nil {
			return false, err
		}
		if page == nil {
			return false, fmt.Errorf("Codeforces returned no submission history")
		}
		for _, submission := range page {
			visit(submission)
		}
		if len(page) < pageSize {
			return true, nil
		}
	}
	return false, nil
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
