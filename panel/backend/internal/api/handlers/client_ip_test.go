package handlers

import (
	"net/http/httptest"
	"testing"
)

func TestClientIPTrustedProxy(t *testing.T) {
	t.Setenv(trustedProxiesEnv, "10.0.0.0/8")

	cases := []struct {
		name   string
		remote string
		xff    string
		xreal  string
		want   string
	}{
		{
			name:   "trusted proxy uses rightmost untrusted hop",
			remote: "10.1.2.3:443",
			xff:    "198.51.100.9, 10.9.9.9",
			want:   "198.51.100.9",
		},
		{
			name:   "spoofed leftmost is ignored",
			remote: "10.1.2.3:443",
			xff:    "1.1.1.1, 198.51.100.9",
			want:   "198.51.100.9",
		},
		{
			name:   "untrusted peer cannot spoof headers",
			remote: "203.0.113.5:443",
			xff:    "1.1.1.1",
			want:   "203.0.113.5",
		},
		{
			name:   "x-real-ip only from trusted peer",
			remote: "10.1.2.3:443",
			xreal:  "198.51.100.22",
			want:   "198.51.100.22",
		},
		{
			name:   "malformed chain fails closed to peer",
			remote: "10.1.2.3:443",
			xff:    "not-an-ip",
			want:   "10.1.2.3",
		},
		{
			name:   "trusted peer without headers",
			remote: "10.1.2.3:443",
			want:   "10.1.2.3",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tc.remote
			if tc.xff != "" {
				r.Header.Set("X-Forwarded-For", tc.xff)
			}
			if tc.xreal != "" {
				r.Header.Set("X-Real-Ip", tc.xreal)
			}
			if got := clientIP(r); got != tc.want {
				t.Fatalf("clientIP() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestClientIPDefaultsToLoopbackProxy(t *testing.T) {
	t.Setenv(trustedProxiesEnv, "")
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:8080"
	r.Header.Set("X-Forwarded-For", "198.51.100.7")
	if got := clientIP(r); got != "198.51.100.7" {
		t.Fatalf("default loopback proxy = %q", got)
	}

	r.RemoteAddr = "[::1]:8080"
	if got := clientIP(r); got != "198.51.100.7" {
		t.Fatalf("default ipv6 loopback proxy = %q", got)
	}
}

func TestClientIPNoneDisablesProxyTrust(t *testing.T) {
	t.Setenv(trustedProxiesEnv, "none")
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:8080"
	r.Header.Set("X-Forwarded-For", "198.51.100.7")
	if got := clientIP(r); got != "127.0.0.1" {
		t.Fatalf("clientIP() = %q, want 127.0.0.1", got)
	}
}
