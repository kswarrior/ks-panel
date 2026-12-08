package dbprov

import (
	"encoding/json"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// hostOptions decodes the free-form per-host options JSON. Unknown keys are
// ignored so the column can carry engine-specific hints without a migration.
func hostOptions(host Host) map[string]string {
	out := map[string]string{}
	raw := strings.TrimSpace(host.Options)
	if raw == "" {
		return out
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return out
	}
	for k, v := range m {
		if s, ok := v.(string); ok {
			out[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(s)
		}
	}
	return out
}

func hostOption(host Host, key, def string) string {
	if v, ok := hostOptions(host)[strings.ToLower(key)]; ok && v != "" {
		return v
	}
	return def
}

// adminAddress is the internal address the panel dials (never exposed to
// instance users).
func adminAddress(host Host) string {
	return net.JoinHostPort(host.Address, strconv.Itoa(host.Port))
}

// publicAddress is what instance users are told to connect to. Operators can
// separate the panel-side private address from the client-facing endpoint.
func publicAddress(host Host) (string, int) {
	if strings.TrimSpace(host.PublicAddress) != "" {
		port := host.PublicPort
		if port <= 0 {
			port = host.Port
		}
		return host.PublicAddress, port
	}
	return host.Address, host.Port
}

func urlUserInfo(user, password string) string {
	return url.UserPassword(user, password).String()
}

func publicHostPort(host Host) string {
	addr, port := publicAddress(host)
	return net.JoinHostPort(addr, strconv.Itoa(port))
}
