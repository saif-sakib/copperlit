package codeforces

import "testing"

func TestContestMatches(t *testing.T) {
	inc := []string{"Div. 2", "Div. 1 + Div. 2", "Educational"}
	exc := []string{"Div. 3", "Div. 4"}

	cases := []struct {
		name string
		want bool
	}{
		{"Codeforces Round 990 (Div. 2)", true},
		{"Codeforces Round 991 (Div. 3)", false},
		{"Codeforces Round 992 (Div. 4)", false},
		{"Educational Codeforces Round 172 (Rated for Div. 2)", true},
		{"Codeforces Round 989, by ETH Zürich (Div. 1 + Div. 2)", true},
		{"Codeforces Global Round 28", false},
	}
	for _, tc := range cases {
		if got := ContestMatches(tc.name, inc, exc); got != tc.want {
			t.Errorf("ContestMatches(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestParseProblemInput(t *testing.T) {
	cases := []struct {
		in   string
		cid  int
		idx  string
		ok   bool
	}{
		{"https://codeforces.com/contest/2042/problem/C", 2042, "C", true},
		{"https://codeforces.com/problemset/problem/1985/D1", 1985, "D1", true},
		{"2042c", 2042, "C", true},
		{"2042#C2", 2042, "C2", true},
		{"invalid", 0, "", false},
	}
	for _, tc := range cases {
		cid, idx, ok := ParseProblemInput(tc.in)
		if cid != tc.cid || idx != tc.idx || ok != tc.ok {
			t.Errorf("ParseProblemInput(%q) = (%d,%q,%v), want (%d,%q,%v)", tc.in, cid, idx, ok, tc.cid, tc.idx, tc.ok)
		}
	}
}
