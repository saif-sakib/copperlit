package vjudge

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchAttemptsSeparatesAcceptedProblemsAndReportsPartialHistory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user/login":
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "fixture"})
			_, _ = w.Write([]byte("success"))
		case "/status/data":
			cookie, err := r.Cookie("session")
			if err != nil || cookie.Value != "fixture" {
				http.Error(w, "missing session", http.StatusUnauthorized)
				return
			}
			rows := []statusRow{
				{OJ: "CodeForces", ProbNum: "2042C", Status: "Accepted"},
				{OJ: "CodeForces", ProbNum: "2042D", Status: "Wrong Answer"},
				{OJ: "Other", ProbNum: "2042E", Status: "Accepted"},
			}
			_ = json.NewEncoder(w).Encode(statusResp{Data: rows, RecordsFiltered: 700})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, HTTP: server.Client()}
	solved, tried, complete, err := client.FetchAttempts("tester", "fixture")
	if err != nil || complete {
		t.Fatalf("expected partial submission history, complete=%t, err=%v", complete, err)
	}
	if len(solved) != 1 || !solved["2042#C"] || len(tried) != 2 || !tried["2042#D"] {
		t.Fatalf("unexpected attempts: solved=%v, tried=%v", solved, tried)
	}
}
