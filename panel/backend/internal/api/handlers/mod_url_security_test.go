package handlers

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsPublicIP(t *testing.T) {
	public := []string{
		"8.8.8.8", "1.1.1.1", "93.184.216.34",
		"2001:4860:4860::8888", "2606:4700:4700::1111",
	}
	for _, s := range public {
		if ip := net.ParseIP(s); !isPublicIP(ip) {
			t.Errorf("isPublicIP(%s) = false, want true", s)
		}
	}
	blocked := []string{
		"0.0.0.0", "127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1",
		"169.254.1.1", "100.64.0.1", "100.127.255.254", "192.0.0.1",
		"192.0.2.1", "198.18.0.1", "198.51.100.1", "203.0.113.1",
		"224.0.0.1", "240.0.0.1", "255.255.255.255",
		"::", "::1", "fc00::1", "fe80::1", "ff02::1",
		"64:ff9b::1", "2001:db8::1", "2002::1",
	}
	for _, s := range blocked {
		if ip := net.ParseIP(s); isPublicIP(ip) {
			t.Errorf("isPublicIP(%s) = true, want false", s)
		}
	}
	if isPublicIP(nil) {
		t.Error("isPublicIP(nil) = true, want false")
	}
}

func TestModRedirectPolicy(t *testing.T) {
	policy := modRedirectPolicy("example.com", "443")
	orig := httptest.NewRequest(http.MethodGet, "https://example.com/a", nil)

	mk := func(raw string, via []*http.Request) error {
		req, err := http.NewRequest(http.MethodGet, raw, nil)
		if err != nil {
			t.Fatalf("build request %q: %v", raw, err)
		}
		return policy(req, via)
	}

	if err := mk("https://example.com/b", []*http.Request{orig}); err != nil {
		t.Errorf("same-host redirect rejected: %v", err)
	}
	if err := mk("https://example.com:8443/b", []*http.Request{orig}); err == nil {
		t.Error("cross-port redirect was allowed")
	}
	if err := mk("https://evil.example/b", []*http.Request{orig}); err == nil {
		t.Error("cross-host redirect was allowed")
	}
	if err := mk("http://example.com/b", []*http.Request{orig}); err == nil {
		t.Error("cross-scheme redirect was allowed")
	}
	if err := mk("https://user:pass@example.com/b", []*http.Request{orig}); err == nil {
		t.Error("credential-bearing redirect was allowed")
	}
	via := []*http.Request{orig, orig, orig}
	if err := mk("https://example.com/d", via); err == nil {
		t.Error("redirect chain longer than 3 was allowed")
	}
}

func TestFetchManifestFromURLRejectsCredentials(t *testing.T) {
	_, err := fetchManifestFromURL(context.Background(), "https://user:pass@example.com/mod.json")
	if err == nil {
		t.Fatal("expected credential URL rejection")
	}
	ue, ok := err.(*allowedURLError)
	if !ok || ue.status != http.StatusBadRequest {
		t.Fatalf("got %T %v, want 400 allowedURLError", err, err)
	}
}

func TestFetchManifestFromURLRejectsNonPublic(t *testing.T) {
	for _, raw := range []string{
		"http://127.0.0.1:8080/mod.json",
		"http://10.0.0.1/mod.json",
		"http://100.64.0.1/mod.json",
		"http://[::1]/mod.json",
	} {
		_, err := fetchManifestFromURL(context.Background(), raw)
		if err == nil {
			t.Errorf("%s: expected rejection", raw)
			continue
		}
		ue, ok := err.(*allowedURLError)
		if !ok || ue.status != http.StatusBadRequest {
			t.Errorf("%s: got %T %v, want 400 allowedURLError", raw, err, err)
		}
	}
}

func TestPortFromHost(t *testing.T) {
	cases := []struct {
		host, scheme, want string
	}{
		{"example.com", "https", "443"},
		{"example.com", "http", "80"},
		{"example.com:8080", "https", "8080"},
		{"[::1]:9090", "http", "9090"},
	}
	for _, c := range cases {
		if got := portFromHost(c.host, c.scheme); got != c.want {
			t.Errorf("portFromHost(%q,%q) = %q, want %q", c.host, c.scheme, got, c.want)
		}
	}
}
