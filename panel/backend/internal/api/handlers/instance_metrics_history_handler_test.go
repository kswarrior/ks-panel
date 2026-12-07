package handlers

import (
	"net/http/httptest"
	"testing"
)

func TestHistoryWindowMinutes(t *testing.T) {
	cases := []struct {
		query string
		want  int
		ok    bool
	}{
		{"", 15, true},
		{"?minutes=30", 30, true},
		{"?minutes=0", 0, false},
		{"?window=15m", 15, true},
		{"?window=1h", 60, true},
		{"?window=6h", 360, true},
		{"?window=24h", 1440, true},
		{"?window=7d", 10080, true},
		{"?window=45m", 45, true},
		{"?window=2h", 120, true},
		{"?window=bogus", 0, false},
		{"?minutes=99999", 10080, true},
	}
	for _, tc := range cases {
		r := httptest.NewRequest("GET", "/api/instances/1/metrics/history"+tc.query, nil)
		got, ok := historyWindowMinutes(r)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("%q = (%d,%v), want (%d,%v)", tc.query, got, ok, tc.want, tc.ok)
		}
	}
}
