// Package themeval validates KS Panel theme specs (the JSON document stored
// in themes.spec) before they are persisted, installed or served for
// rollback. It is shared by every ingest path (JSON create, multipart
// upload, URL install, marketplace install, update, rollback) so a theme
// can never reach the database through a weaker door.
//
// The validator is deliberately strict on structural invariants (size caps,
// JSON object shape, charset allowlists, safe URLs, balanced CSS braces) and
// lenient on forward compatibility: unknown top-level sections produce a
// warning, not an error, so a newer panel can serve themes written for a
// newer schema.
package themeval

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

const (
	// MaxIDLen bounds theme ids. The MySQL VARCHAR(255) rewrite of the TEXT
	// primary key makes 64 a comfortable, portable ceiling.
	MaxIDLen          = 64
	MaxNameLen        = 120
	MaxDescriptionLen = 512
	// MaxSpecBytes caps the serialized spec. Real specs are ~8 KiB; 1 MiB is
	// generous headroom for settings/scheme extensions without letting a
	// hostile upload bloat the DB or every page-load payload.
	MaxSpecBytes      = 1 << 20
	MaxCustomCSSBytes = 256 << 10
	MaxSettings       = 64
	MaxExtendsDepth   = 8
	MaxSlotSnippetLen = 4096
)

var idRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
var scopeRe = regexp.MustCompile(`^(area|page):[A-Za-z0-9._-]{1,120}$`)
var settingKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
var colorRe = regexp.MustCompile(`(?i)^(#[0-9a-f]{3,8}|rgba?\(\s*\d{1,3}\s*,\s*\d{1,3}\s*,\s*\d{1,3}\s*(,\s*(0|1|0?\.\d+)\s*)?\)|hsla?\([^)]{1,64}\)|var\(--[a-z0-9-]{1,64}\))$`)
var settingCSSVarRe = regexp.MustCompile(`^--ks-[a-z0-9-]{1,64}$`)

// ValidID reports whether s is a safe theme id.
func ValidID(s string) bool { return idRe.MatchString(s) }

// ValidScope reports whether s is a legal assignment scope ("area:x" or
// "page:x.y"). Anything else would be persisted verbatim and re-broadcast to
// every client on every page load, so reject it outright.
func ValidScope(s string) bool { return scopeRe.MatchString(s) }

// ValidSettingKey reports whether s is a legal theme-settings key.
func ValidSettingKey(s string) bool { return settingKeyRe.MatchString(s) }

// ValidSettingCSSVar reports whether v is a safe --ks-* custom property name.
func ValidSettingCSSVar(s string) bool { return settingCSSVarRe.MatchString(s) }

// knownSections is the set of top-level spec sections this panel understands.
// Unknown keys are warnings (forward compat), never errors.
var knownSections = map[string]bool{
	"background": true, "card": true, "sidebar": true, "button": true,
	"header": true, "typography": true, "accent": true, "shape": true,
	"loading": true, "tabs": true, "dropdowns": true, "pill": true,
	"menu": true, "forms": true, "components": true, "utilities": true,
	"cards": true, "count": true, "scroll": true, "customCSS": true,
	// Cross-cutting sections added with the theme-engine overhaul.
	"extends": true, "schemes": true, "settings": true, "extensions": true,
}

// objectSections must decode to JSON objects when present.
var objectSections = []string{
	"background", "card", "sidebar", "button", "header", "typography",
	"accent", "shape", "loading", "tabs", "dropdowns", "pill", "menu",
	"forms", "components", "utilities", "cards", "count", "scroll",
	"customCSS", "schemes", "settings", "extensions",
}

// urlKeys are leaf keys whose string values must be safe web URLs (or absent).
var urlKeys = map[string]bool{
	"image_url": true, "video_url": true, "bg_image": true, "bg_video": true,
	"url": true, "poster": true, "preview_image": true,
}

// Validation collects the outcome of checking a spec.
type Validation struct {
	// Errors are fatal: the theme must not be installed/saved.
	Errors []string
	// Warnings are advisory: install may proceed, but the author is told.
	Warnings []string
	// Spec is the parsed top-level object (nil when JSON decoding failed).
	Spec map[string]any
}

func (v *Validation) addErr(format string, args ...any)  { v.Errors = append(v.Errors, fmt.Sprintf(format, args...)) }
func (v *Validation) addWarn(format string, args ...any) { v.Warnings = append(v.Warnings, fmt.Sprintf(format, args...)) }

// customCSS findings shared by the dedicated check and the section walker.
func checkCSS(css string, where string, v *Validation) {
	if len(css) > MaxCustomCSSBytes {
		v.addErr("%s: custom CSS exceeds %d bytes", where, MaxCustomCSSBytes)
		return
	}
	lower := strings.ToLower(css)
	if strings.Contains(lower, "</style") {
		v.addErr("%s: custom CSS contains %q, which breaks out of the style element", where, "</style")
	}
	for _, bad := range []string{"javascript:", "expression(", "-moz-binding", "behavior:"} {
		if strings.Contains(lower, bad) {
			v.addErr("%s: custom CSS contains forbidden token %q", where, bad)
		}
	}
	if n := strings.Count(css, "{") - strings.Count(css, "}"); n != 0 {
		v.addErr("%s: unbalanced braces in custom CSS (%+d)", where, n)
	}
	if n := strings.Count(css, "(") - strings.Count(css, ")"); n != 0 {
		v.addErr("%s: unbalanced parentheses in custom CSS (%+d)", where, n)
	}
	// @import is legal CSS; only allow remote https sources.
	for _, line := range strings.Split(css, "\n") {
		trim := strings.TrimSpace(strings.ToLower(line))
		if !strings.HasPrefix(trim, "@import") {
			continue
		}
		if !strings.Contains(trim, "https://") {
			v.addWarn("%s: @import without an https:// URL is ignored by the panel", where)
		}
	}
}

// validURL reports whether raw is an acceptable media URL: http(s), blob:,
// data:image/, data:video/, or a root-relative path. Everything else (file:,
// javascript:, data:text/html, ...) is rejected.
func validURL(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return true // empty means "no media"
	}
	if strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") {
		return true
	}
	if strings.HasPrefix(s, "blob:") {
		return true
	}
	if strings.HasPrefix(s, "data:image/") || strings.HasPrefix(s, "data:video/") {
		return len(s) <= 11<<20 // ~10 MiB base64 payload + prefix
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http"
}

// walkURLs inspects every string leaf whose key suggests a URL.
func walkURLs(node any, path string, v *Validation) {
	switch t := node.(type) {
	case map[string]any:
		for k, val := range t {
			walkURLs(val, path+"."+k, v)
		}
	case []any:
		for i, val := range t {
			walkURLs(val, fmt.Sprintf("%s[%d]", path, i), v)
		}
	case string:
		key := path[strings.LastIndex(path, ".")+1:]
		if urlKeys[key] || strings.HasSuffix(key, "_url") {
			if !validURL(t) {
				v.addErr("%s: unsafe or unsupported URL %q", path, truncate(t, 120))
			} else if len(t) > 4096 && !strings.HasPrefix(t, "data:") {
				v.addErr("%s: URL exceeds 4096 bytes", path)
			}
		}
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
