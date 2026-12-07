package handlers

import (
	"net"
	"net/netip"
	"os"
	"strings"
)

const (
	trustedProxiesEnv     = "KSPANEL_TRUSTED_PROXIES"
	defaultTrustedProxies = "127.0.0.1/32,::1/128"
)

// trustedProxyPrefixes parses KSPANEL_TRUSTED_PROXIES (comma-separated IPs or
// CIDRs). The default trusts only loopback, which covers the common nginx /
// Caddy-on-the-same-host deployment without letting arbitrary XFF headers
// through. Set it to "none" to trust no proxy at all.
func trustedProxyPrefixes() []netip.Prefix {
	raw := strings.TrimSpace(os.Getenv(trustedProxiesEnv))
	if raw == "" {
		raw = defaultTrustedProxies
	}
	if strings.EqualFold(raw, "none") {
		return nil
	}
	var out []netip.Prefix
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if p, err := netip.ParsePrefix(part); err == nil {
			out = append(out, p.Masked())
			continue
		}
		if a, err := netip.ParseAddr(part); err == nil {
			out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
		}
	}
	if len(out) == 0 {
		p, _ := netip.ParsePrefix(defaultTrustedProxies[:len("127.0.0.1/32")])
		return []netip.Prefix{p}
	}
	return out
}

func parseRemoteIP(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(raw); err == nil {
		raw = host
	}
	raw = strings.Trim(raw, "[]")
	a, err := netip.ParseAddr(raw)
	if err != nil {
		return ""
	}
	return a.Unmap().String()
}

func remoteIP(remoteAddr string) string {
	return parseRemoteIP(remoteAddr)
}

func ipInPrefixes(ip string, prefixes []netip.Prefix) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	a = a.Unmap()
	for _, p := range prefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
}
